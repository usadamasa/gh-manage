# release-go-binaries

Go のバイナリを OS と CPU ごとに作り、checksum と一緒に draft の Release へ載せてから公開する。
Release は公開すると書き換えられない設定なので、載せ終えてから公開する。
途中で落ちると draft が残る。job をやり直せば、同じタグの draft に載せ直して公開する。

バイナリは、同じ commit からは同じ byte 列になる。Go の版は go.mod のもの (toolchain 行、無ければ go 行) に固定し、
`CGO_ENABLED=0`、`-trimpath`、`-buildvcs=false`、`-ldflags='-s -w -buildid='` で作る。
呼び出し側はリポジトリに sha256 を置いておき、利用者の手元では、Release から取った物をその sha256 と照合できる。

## 入力

| 名前 | 内容 |
| --- | --- |
| `tag` | 載せる Release のタグ。`upload: false` のときは要らない |
| `packages` | 1 行に 1 つ、`<名前>=<package のパス>`。`<名前>-<GOOS>-<GOARCH>` という名前で作る |
| `platforms` | 空白で区切った `<GOOS>-<GOARCH>`。既定は `linux-amd64 linux-arm64 darwin-arm64` |
| `working-directory` | Go の module のディレクトリ。既定は `.` |
| `ldflags` | `-s -w -buildid=` の後ろへ足す ldflags。既定は空 |
| `extra-files` | 1 行に 1 つ、バイナリと一緒に載せるファイル (`working-directory` からの相対)。checksum にも並ぶ |
| `checksums` | checksum のファイル名。既定は `checksums.txt` |
| `upload` | `false` のときは作るだけで、Release に触れない。PR で sha256 を突き合わせるのに使う。既定は `true` |
| `create` | `true` のとき、タグの Release が無ければ、checkout した commit にタグを打って draft で作る。既定は `false` |
| `publish` | `false` のときは draft のまま残す。既定は `true` |
| `token` | `contents: write` の token。載せる step にだけ渡す。既定は `github.token` |

## 出力

| 名前 | 内容 |
| --- | --- |
| `dir` | バイナリと checksum のファイルを作ったディレクトリ |

## 使い方

tagpr が draft で作った Release に載せる。`.tagpr` は `release = draft` にする。
`contents: write` は、この action を呼ぶ job にだけ付ける。ビルドの step には token を渡さない。
`vYYYY.MMDD.N` は [actions の「呼び方」](../README.md#呼び方) に従って置き換える。

```yaml
jobs:
  tagpr:
    runs-on: ubuntu-latest
    outputs:
      tag: ${{ steps.tagpr.outputs.tag }}
    steps:
      - uses: actions/checkout@v7.0.1
        with:
          persist-credentials: false
      - id: tagpr
        uses: usadamasa/gh-manage/actions/tagpr@vYYYY.MMDD.N
        with:
          client-id: ${{ vars.TAGPR_CLIENT_ID }}
          private-key: ${{ secrets.TAGPR_PRIVATE_KEY }}

  release-assets:
    needs:
      - tagpr
    if: needs.tagpr.outputs.tag != ''
    runs-on: ubuntu-latest
    permissions:
      contents: write
    steps:
      - uses: actions/checkout@v7.0.1
        with:
          ref: ${{ needs.tagpr.outputs.tag }}
          persist-credentials: false
      - uses: usadamasa/gh-manage/actions/release-go-binaries@vYYYY.MMDD.N
        with:
          tag: ${{ needs.tagpr.outputs.tag }}
          packages: |
            writing-gate=./cmd/writing-gate
```

PR では `upload: false` で作り、リポジトリに置いた sha256 と突き合わせる。

```yaml
      - id: build
        uses: usadamasa/gh-manage/actions/release-go-binaries@vYYYY.MMDD.N
        with:
          upload: false
          packages: |
            writing-gate=./cmd/writing-gate
      - run: diff release-binaries.sha256 "$DIR/checksums.txt"
        env:
          DIR: ${{ steps.build.outputs.dir }}
```
