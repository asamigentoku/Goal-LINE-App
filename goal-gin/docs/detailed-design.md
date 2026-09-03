# Goal LINE App 詳細設計書

## 1. パッケージ構成

```text
goal-gin/
├── cmd/
│   ├── api/          # LINE Webhook・画像配信
│   ├── richmenu/     # Rich Menuの作成・画像登録・Default設定
│   ├── scheduler/    # 期限到来スケジュールをQueueへ投入
│   └── worker/       # Queueを消費してLINE Pushを送信
├── internal/
│   ├── client/       # LINE・YouTubeクライアント
│   ├── config/       # 環境別設定の読み込みと検証
│   ├── database/     # SQL Server接続・AutoMigrate
│   ├── handler/      # LINEイベントとHTTPの境界
│   ├── langchain/    # Gemini AgentとFunction Calling tools
│   ├── model/        # GORMモデル・会話状態
│   ├── queue/        # Azure Queue Adapter
│   ├── repository/   # SQL Server永続化
│   ├── service/      # 会話・予定・scheduler・worker
│   └── storage/      # Blob画像ストレージ抽象化
└── docs/
```

依存方向は `cmd/handler → service → repository・queue・storage` とする。外部サービス固有コードはAdapterへ閉じ込め、ServiceはInterface経由で利用する。

```mermaid
flowchart TD
    Cmd[cmd] --> Handler[handler]
    Cmd --> Service[service]
    Handler --> Service
    Service --> Repo[repository]
    Service --> Queue[queue interface]
    Service --> Store[storage interface]
    Service --> Agent[langchain]
    Repo --> DB[(SQL Server)]
    Queue --> AQ[Azure Queue SDK]
    Store --> AB[Azure Blob SDK]
    Agent --> Gemini[Gemini]
```

## 2. データモデル

```mermaid
erDiagram
    USERS ||--o{ REMINDER_SCHEDULES : has
    USERS ||--o{ NOTIFICATIONS : receives
    REMINDER_SCHEDULES ||--o{ NOTIFICATIONS : creates

    USERS {
        bigint id PK
        string line_user_id UK
        string phase
        string goal
        string oshi
        string oshi_image_url
        string timezone
        datetime created_at
        datetime updated_at
    }
    REMINDER_SCHEDULES {
        bigint id PK
        bigint user_id FK
        string name UK
        string time_of_day
        string timezone
        string message
        bool enabled
        datetime next_run_at
    }
    NOTIFICATIONS {
        bigint id PK
        bigint schedule_id FK
        bigint user_id FK
        string dedup_key UK
        datetime scheduled_at
        string status
        datetime sent_at
        string last_error
    }
```

`reminder_schedules` の一意制約は `(user_id, name)`。同じ予定名を再指定した場合は時刻と文面を更新する。`notifications.dedup_key` は `{schedule_id}:{scheduled_at RFC3339}` とし、同じ実行回の重複Queue投入を防ぐ。

## 3. 会話状態

```mermaid
stateDiagram-v2
    [*] --> AskGoal: 初回メッセージ
    AskGoal --> AskOshi: 目標を保存
    AskOshi --> AskImage: 推しを保存・Agent生成
    AskImage --> Chat: 画像をBlobへ保存
    Chat --> Chat: AIチャット・Tool実行
```

初回メッセージではUserを作成し、`default-morning / 09:30` の日次予定をUpsertする。会話セッションはユーザー単位のmutexで直列化する。

## 4. LINE Messaging API UI

`handler.replyMessages`がServiceの応答をLINE Messageオブジェクトへ変換する。初期質問では`QuickReply`、登録完了では`FlexMessage`を生成する。長文は4500文字で分割し、最大5メッセージに制限する。

```mermaid
flowchart LR
    Menu[Rich Menu 2500x843] --> Goal[目標サポート]
    Menu --> Reminder[通知設定]
    Menu --> Recommend[おすすめ動画]
    Goal -->|message action| Chat[LINE Chat]
    Reminder -->|message action| Function[Schedule Function Calling]
    Recommend -->|message action| YouTube[YouTube Tool]
```

## 5. Function Calling

Tool名は `schedule_daily_reminder`。Agentへ次のJSON形式を要求する。

```json
{
  "name": "筋トレ",
  "time": "19:30",
  "message": "筋トレの時間だよ。今日も頑張ろう！"
}
```

処理手順：

1. JSONを構造体へデコードする。
2. `time` が24時間制の `HH:MM` か検証する。
3. `APP_TIMEZONE` を使って次回実行日時を求め、UTCへ変換する。
4. Userを取得または作成する。
5. `(user_id, name)` をキーにScheduleをUpsertする。
6. Tool結果をAgentへ返し、ユーザーへ設定完了を応答する。

## 6. Schedulerアルゴリズム

```mermaid
flowchart TD
    Tick[1分Ticker] --> Due[next_run_at <= nowを最大100件取得]
    Due --> Dedup[Notificationを一意キーでINSERT]
    Dedup -->|既存| Skip[Skip]
    Dedup -->|新規| Enqueue[Azure Queueへ投入]
    Enqueue -->|失敗| Rollback[Notification削除・次回再試行]
    Enqueue -->|成功| Queued[Notificationをqueuedへ]
    Queued --> Advance[Scheduleを翌日の同時刻へ]
```

日付加算はタイムゾーン上で行い、DSTが存在する地域でも現地時刻の日次予定を維持する。SchedulerはSIGINT/SIGTERMを受けると安全に終了する。

## 7. Workerアルゴリズム

```mermaid
flowchart TD
    Poll[QueueをPoll] --> Empty{Messageあり}
    Empty -->|なし| Wait[設定秒数待機]
    Empty -->|あり| Status[Notification status確認]
    Status -->|sent| Delete[Queueから削除]
    Status -->|未送信| Push[LINE Push Message]
    Push -->|成功| MarkSent[DBをsentへ更新]
    MarkSent --> Delete
    Push -->|失敗| MarkFailed[DBをfailedへ更新]
    MarkFailed --> Retry[Visibility Timeout後に再配信]
```

QueueのVisibility Timeoutは2分。Workerは送信成功後にのみQueueメッセージを削除する。DB更新とQueue削除の間で停止しても、次回は`sent`判定によりLINEへ再送せずQueueだけ削除する。

## 8. 環境設定

設定の優先順位はOS環境変数、`.env.{APP_ENV}`、`.env`。実値ファイルはGit管理しない。

| 変数 | API | Scheduler | Worker | 説明 |
|---|:---:|:---:|:---:|---|
| `APP_ENV` | ✓ | ✓ | ✓ | `local` / `production` |
| `SQLSERVER_DSN` | ✓ | ✓ | ✓ | SQL Server接続文字列 |
| `AZURE_STORAGE_CONNECTION_STRING` | ✓ | ✓ | ✓ | AzuriteまたはAzure Storage |
| `AZURE_BLOB_CONTAINER` | ✓ |  |  | 推し画像Container |
| `AZURE_QUEUE_NAME` |  | ✓ | ✓ | Reminder Queue |
| `LINE_CHANNEL_SECRET` | ✓ |  |  | Webhook署名検証 |
| `LINE_CHANNEL_ACCESS_TOKEN` | ✓ |  | ✓ | Reply / Push送信 |
| `GEMINI_API_KEY` | ✓ |  |  | Agent |
| `YOUTUBE_API_KEY` | ✓ |  |  | 検索Tool |
| `APP_TIMEZONE` | ✓ | ✓ |  | 予定計算。既定Asia/Tokyo |

## 9. Azure / Terraform

Terraform管理対象：Resource Group、Storage Account、private Blob Container、Queue、Azure SQL Server/Database、ACR、Log Analytics、Container Apps Environment、API/Scheduler/Worker Container Apps、ACR Pull用Managed Identity。

Table Storageは定義しない。Terraform stateはAzure Storage backendへ保存し、production applyはGitHub ActionsのOIDCで認証する。秘密値はGitHub Environment `production` のSecretsから`sensitive`変数へ渡す。

## 10. CI/CD

```mermaid
flowchart LR
    PR[Pull Request] --> CI[CI]
    CI --> Mod[go mod tidy diff]
    CI --> Lint[golangci-lint]
    CI --> Test[go test race]
    CI --> Build[3 binaries and images]
    CI --> TFV[Terraform fmt validate]

    Main[main push] --> OIDC[Azure OIDC Login]
    OIDC --> Apply1[Terraform foundation apply]
    Apply1 --> Push[API Scheduler WorkerをACRへPush]
    Push --> Apply2[新image tagでTerraform apply]
    Apply2 --> Apps[Azure Container Apps revisions]
```

productionはGitHub Environmentの承認ルールを設定する。`concurrency: production` により同時デプロイを禁止する。Docker image tagはcommit SHAとし、過去SHAを指定したTerraform applyでロールバックできる。

## 11. テスト方針

- Unit: Config検証、会話状態、画像保存Interface、時刻計算、メッセージ分割。
- Integration: Azurite Blob/Queue、SQL Server repository、Scheduler→Queue、WorkerのLINE client fake。
- Static: `gofmt`, `goimports`, `golangci-lint`, `go vet`, `go mod tidy -diff`。
- CI build: API、Scheduler、Workerの各binaryとDocker image。
- LINE UI: Quick Reply/FlexのMessage JSON、Rich Menu領域の境界値を検証する。

## 12. エラー処理・運用

- Blob未存在はHTTP 404、Storage障害は500としてログへ記録する。
- Queue投入失敗時は新規Notificationを削除し、Scheduleを進めず次Tickで再試行する。Queue投入直後に停止した場合は同じNotification IDで再投入する。
- LINE Push失敗時は`failed`とエラーをDBへ保存し、Queueメッセージを残す。
- LINE Pushのretry keyはNotification IDから決定的に生成し、送信応答前後の停止でもMessaging API側の重複を抑止する。
- API、Scheduler、Workerは構造化ログへの移行余地を残す。productionではLog AnalyticsでContainer Appsログを確認する。
