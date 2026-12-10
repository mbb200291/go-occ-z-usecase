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

Requires Go 1.27.1 and an OCC checkout with the create and delete API
(`feat/support-create-delete`). The module resolves OCC three levels up.
To set up a local checkout, run this from the OCC repository root:

```sh
git clone https://github.com/mbb200291/go-occ-z-usecase.git .worktrees/go-occ-z-usecase
cd .worktrees/go-occ-z-usecase/matrix-lifecycle
```
