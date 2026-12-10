package main

import (
	"errors"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mbb200291/go-occ-z/occ"
)

type cells struct{}

func cellPath(target string) string { return filepath.Join("cells", target) }

func (cells) Read(target string) (any, bool, error) {
	data, err := os.ReadFile(cellPath(target))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	value, err := (cells{}).UnSerialize(data)
	return value, true, err
}

func (cells) Serialize(value any) ([]byte, error) {
	if value != '0' && value != '1' {
		return nil, fmt.Errorf("invalid cell value %v", value)
	}
	return []byte{byte(value.(rune))}, nil
}

func (cells) UnSerialize(data []byte) (any, error) {
	if len(data) != 1 || (data[0] != '0' && data[0] != '1') {
		return nil, fmt.Errorf("invalid cell contents %q", data)
	}
	return rune(data[0]), nil
}

func (a cells) Write(target string, value any) error {
	data, err := a.Serialize(value)
	if err != nil {
		return err
	}
	// Publish a whole cell at once, so concurrent readers see a complete value.
	file, err := os.CreateTemp("cells", ".cell-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), cellPath(target)); err != nil {
		return err
	}
	return syncCells()
}

func (cells) Delete(target string) error {
	if err := os.Remove(cellPath(target)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return syncCells()
}

func syncCells() error {
	dir, err := os.Open("cells")
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

func key(row, col int) string { return fmt.Sprintf("%d-%d", row, col) }

type point struct {
	row, col int
	attempts int
}

type cellContext interface {
	ReadData(string) (any, bool, error)
	SetData(string, any) error
	DeleteData(string) error
}

func (p *point) Execute(ctx occ.Context) (any, error) {
	return nil, p.advance(ctx)
}

func (p *point) advance(ctx cellContext) error {
	p.attempts++
	target := key(p.row, p.col)
	value, exists, err := ctx.ReadData(target)
	if err != nil {
		return err
	}
	switch {
	case !exists:
		return ctx.SetData(target, '1')
	case value == '1':
		return ctx.SetData(target, '0')
	default:
		return ctx.DeleteData(target)
	}
}

type directContext struct{ cells }

func (c directContext) ReadData(target string) (any, bool, error) {
	return c.Read(target)
}

func (c directContext) SetData(target string, value any) error {
	return c.Write(target, value)
}

func (c directContext) DeleteData(target string) error {
	return c.Delete(target)
}

// Each coordinate contributes a full cycle. Shuffle the individual
// hits so they can land in different rounds.
func planPoints(n int, seed int64) []point {
	rng := rand.New(rand.NewSource(seed))
	points := make([]point, 0, 3*n*n)
	for row := range n {
		for col := range n {
			p := point{row: row, col: col}
			points = append(points, p, p, p)
		}
	}
	rng.Shuffle(len(points), func(i, j int) { points[i], points[j] = points[j], points[i] })
	return points
}

func matrix(n int, hits []int) (string, error) {
	var out strings.Builder
	var mismatch error
	for row := range n {
		for col := range n {
			target := key(row, col)
			value, exists, err := (cells{}).Read(target)
			if err != nil {
				return "", err
			}
			actual := '·'
			if exists {
				actual = value.(rune)
			}
			want := [3]rune{'·', '1', '0'}[hits[row*n+col]%3]
			if actual != want && mismatch == nil {
				mismatch = fmt.Errorf("cell (%d,%d): got %c, want %c", row, col, actual, want)
			}
			fmt.Fprintf(&out, "%c ", actual)
		}
		out.WriteByte('\n')
	}
	return out.String(), mismatch
}

func run(n, parallel int, noOCC bool) error {
	const (
		seed     = 42
		interval = 500 * time.Millisecond
	)
	if n < 2 || n > 256 || parallel < 1 {
		return errors.New("require 2 <= n <= 256 and positive workers")
	}
	dir, err := os.MkdirTemp("", "occ-matrix-lifecycle-")
	if err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	if err := os.Mkdir("cells", 0700); err != nil {
		return err
	}
	var mgr occ.Manager
	mode := "direct parallel writes"
	if !noOCC {
		mgr, err = occ.NewManager(cells{})
		if err != nil {
			return err
		}
		mode = "OCC"
	}
	fmt.Printf("mode: %s\n", mode)
	fmt.Printf("directory: %s\n· absent | 1 and 0 exist | seed=%d\n", dir, seed)
	points := planPoints(n, seed)
	count := len(points)
	fmt.Printf("Planned %d hits across %d cells\n", count, n*n)
	hits := make([]int, n*n)
	initial, err := matrix(n, hits)
	if err != nil {
		return err
	}
	fmt.Printf("Initial\n%s\n", initial)
	extra := 0
	var verificationErr error
	for first := 0; first < count; first += parallel {
		batch := points[first : first+min(parallel, count-first)]
		errs := make([]error, len(batch))
		var workers sync.WaitGroup
		for i := range batch {
			workers.Go(func() {
				if noOCC {
					errs[i] = batch[i].advance(directContext{})
					return
				}
				_, errs[i] = mgr.Run([]occ.Command{&batch[i]})
			})
		}
		workers.Wait()
		for i, p := range batch {
			if errs[i] != nil {
				return fmt.Errorf("point %d at (%d,%d): %w", first+i+1, p.row, p.col, errs[i])
			}
			retries := p.attempts - 1
			extra += retries
			hits[p.row*n+p.col]++
			fmt.Printf("point %d at (%d,%d), retries=%d\n", first+i+1, p.row, p.col, retries)
		}
		view, err := matrix(n, hits)
		fmt.Printf("\nAfter %d points\n%s\n", first+len(batch), view)
		if err != nil {
			if !noOCC || view == "" {
				return err
			}
			fmt.Printf("Mismatch after %d points: %v\n", first+len(batch), err)
			if verificationErr == nil {
				verificationErr = err
			}
		}
		if first+len(batch) < count {
			time.Sleep(interval)
		}
	}
	// Check the final disk state against zero independently of the running totals.
	clear(hits)
	if _, err := matrix(n, hits); err != nil {
		return fmt.Errorf("final matrix must be empty: %w", err)
	}
	if verificationErr != nil {
		return fmt.Errorf("a round did not match its expected state: %w", verificationErr)
	}
	fmt.Printf("PASS: all %d cells are absent. Extra attempts: %d\n", n*n, extra)
	return nil
}

func main() {
	n := flag.Int("n", 6, "matrix side length")
	parallel := flag.Int("workers", 3, "maximum points to drop in parallel per round")
	noOCC := flag.Bool("no-occ", false, "write directly without OCC validation")
	flag.Parse()
	if err := run(*n, *parallel, *noOCC); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
}
