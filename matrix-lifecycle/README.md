# Matrix lifecycle demo

Each point is one transaction on one cell. A hit advances that cell through
`absent → 1 → 0 → absent`. The demo plans exactly three hits per cell and
shuffles all `3 × n × n` hits before execution. Retries are additional
attempts of the same hit and do not change the planned count.

```sh
go run . -n 5 -workers 3
go run . -n 2 -workers 6 -no-occ
```

`-n` is the matrix side length. `-workers` is the maximum number of points
dropped at once. Their coordinates can be scattered or overlap. OCC retries
conflicts, and the demo prints the retry count for each point after the round.
With `-no-occ`, points read and write directly, so concurrent hits can be lost.

The demo prints and checks the full matrix after each round, with a 500 ms
pause between rounds. Every cell should be absent at the end. Each existing
cell is a file named `cells/<row>-<col>` in the printed temporary directory.

Requires Go 1.25.0 or newer (including sync.WaitGroup.Go). Uses the published
go-occ-z v0.2.0 module; no sibling checkout is needed.

```sh
git clone https://github.com/mbb200291/go-occ-z-usecase.git
cd go-occ-z-usecase/matrix-lifecycle
go mod download
go test -race -count=1 -timeout=5m ./...
go vet ./...
```

The regression test runs the demo in isolated subprocesses with overlapping
hits and verifies successful completion and an empty cells directory.
The direct mode is a comparison, not a guarantee of a mismatch on every run.
