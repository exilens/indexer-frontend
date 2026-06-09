# indeXer

Minimal server-rendered javascript-free frontend for an XNS indeXer.

Canonical repository: `https://github.com/exilens/indexer-frontend`

```sh
go build -o indexer .
./indexer \
  --indexer http://127.0.0.1:8087 \
  --listen 127.0.0.1:8090
```

Open the explicitly selected listen address:

```text
http://127.0.0.1:8090
```

Both `--indexer` and `--listen` are required.
