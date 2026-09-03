# Goal LINE App

LINE上で、推しと一緒に目標達成を支援するGoアプリです。GeminiのTool Calling、Azure Blob/Queue、SQL Server、定時LINE Push、Quick Reply/Flex Message/Rich Menuを利用します。

## 構成

- `goal-gin/cmd/api`: LINE Webhook API
- `goal-gin/cmd/scheduler`: DBの期限到来予定をAzure Queueへ投入
- `goal-gin/cmd/worker`: Queueを消費しLINE Pushを送信
- `goal-gin/cmd/richmenu`: Rich Menu初期設定CLI
- `infra/docker-compose.yml`: local用Azurite（Blob/Queueのみ）・SQL Server
- `infra/terraform`: production用Azureリソース
- `goal-gin/docs`: 外部設計書・詳細設計書

## local起動

```bash
cp goal-gin/.env.local.example goal-gin/.env.local
docker compose -f infra/docker-compose.yml up -d
cd goal-gin
go run ./cmd/api
```

別ターミナルでSchedulerとWorkerを起動します。

```bash
cd goal-gin
go run ./cmd/scheduler
go run ./cmd/worker
```

`.env.local` のLINE、Gemini、YouTubeの値と`BASE_URL`は実環境に合わせて設定してください。実値ファイルはGit管理対象外です。

## Rich Menu

2500x843のPNGまたはJPEGを用意して実行します。

```bash
cd goal-gin
go run ./cmd/richmenu ./path/to/rich-menu.png
```

## 品質チェック

```bash
cd goal-gin
gofmt -w cmd internal
golangci-lint run ./...
go test -race ./...
go vet ./...
```

`internal/repository`にはSQL Serverに対する統合テストがあり、`SQLSERVER_DSN`が未設定の場合は自動でスキップされます。`docker compose -f infra/docker-compose.yml up -d`でlocal SQL Serverを起動した上で実行してください。

```bash
SQLSERVER_DSN='sqlserver://sa:LocalPassw0rd!@localhost:1433?database=goal_line&encrypt=disable' go test ./internal/repository/...
```

## production

productionインフラとContainer AppsはTerraformで管理し、mainブランチへのpushでGitHub ActionsからAzureへデプロイします。事前にGitHub Environment `production` へAzure OIDC、Terraform backend、APIキー類のSecretsを登録してください。詳細は[詳細設計書](goal-gin/docs/detailed-design.md)を参照してください。
