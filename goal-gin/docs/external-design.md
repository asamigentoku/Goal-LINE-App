# Goal LINE App 外部設計書

## 1. 目的

LINE上でユーザーの目標と「推し」を登録し、生成AIによる目標達成支援、画像付き応答、YouTube検索、ロードマップ作成、時刻指定のリマインドを提供する。

初回利用時には毎日09:30（既定タイムゾーンはAsia/Tokyo）の応援通知を登録する。ユーザーが「毎日19:30に筋トレするよう通知して」などと依頼した場合、AIのFunction Callingによって日次スケジュールを保存し、指定時刻にLINE Pushメッセージを配信する。

## 2. システム構成

```mermaid
flowchart LR
    User[LINEユーザー] -->|Webhook| LINE[LINE Messaging API]
    LINE -->|POST callback| API[API Container App]
    API --> Gemini[Gemini API]
    API --> YouTube[YouTube Data API]
    API --> SQL[(Azure SQL Database)]
    API --> Blob[(Azure Blob Storage)]

    Scheduler[Scheduler Container App] -->|期限検索| SQL
    Scheduler -->|ReminderJob| Queue[[Azure Queue Storage]]
    Worker[Worker Container App] -->|Dequeue| Queue
    Worker -->|送信済み更新| SQL
    Worker -->|Push Message| LINE

    TF[Terraform] -.構築.-> SQL
    TF -.構築.-> Blob
    TF -.構築.-> Queue
    TF -.構築.-> API
    TF -.構築.-> Scheduler
    TF -.構築.-> Worker
```

## 3. 機能一覧

| ID | 機能 | 概要 |
|---|---|---|
| F-01 | LINE Webhook | 署名を検証し、テキスト・画像イベントを受け付ける |
| F-02 | 初期登録 | 目標、推し、推し画像を対話形式で登録する |
| F-03 | AIチャット | 推しの雰囲気を反映して目標達成を支援する |
| F-04 | 外部検索 | YouTube動画・応援BGMを検索する |
| F-05 | ロードマップ | 目標達成手順を生成する |
| F-06 | 既定通知 | 初回利用時に毎日09:30の応援通知を登録する |
| F-07 | 日次予定登録 | Function Callingでユーザー指定の時刻・予定をDBへ保存する |
| F-08 | 通知配信 | SchedulerがQueueへ投入し、WorkerがLINE Pushを送る |
| F-09 | 画像配信 | Blob Storageの推し画像をLINEのSenderアイコンとして公開する |
| F-10 | LINEリッチUI | Quick Reply、Flex Message、Rich Menuで操作導線を提供する |

### LINE UI方針

- 初期質問にはQuick Replyで目標・推しの回答例を提示する。
- 登録完了と通知設定完了はFlex Messageのカードで表示する。
- Rich Menuには「目標サポート」「通知設定」「おすすめ」の3導線を配置する。
- Rich Menu画像は2500x843のPNG/JPEGとし、`cmd/richmenu`から環境ごとに登録する。
- リッチUI非対応時にも内容が伝わるよう、全メッセージに代替テキストを設定する。

## 4. 利用者フロー

```mermaid
sequenceDiagram
    actor U as ユーザー
    participant L as LINE
    participant A as API
    participant D as Azure SQL
    participant B as Blob Storage
    participant G as Gemini

    U->>L: 最初のメッセージ
    L->>A: Webhook
    A->>D: ユーザーと09:30通知を登録
    A-->>L: 目標を質問
    U->>L: 目標を回答
    A-->>L: 推しを質問
    U->>L: 推しを回答
    A->>D: 目標と推しを保存
    A->>G: 会話Agentを初期化
    A-->>L: 推し画像を要求
    U->>L: 画像送信
    A->>B: 画像保存
    A-->>L: 登録完了
```

## 5. リマインド配信フロー

```mermaid
sequenceDiagram
    actor U as ユーザー
    participant A as API
    participant G as Gemini Agent
    participant D as Azure SQL
    participant S as Scheduler
    participant Q as Azure Queue
    participant W as Worker
    participant L as LINE API

    U->>A: 毎日19:30に筋トレを通知して
    A->>G: ユーザーメッセージ
    G->>A: schedule_daily_reminderを呼出
    A->>D: 日次予定をUpsert
    A-->>U: 設定完了
    loop 1分ごと
        S->>D: next_run_at以下を検索
        S->>D: 通知IDを一意キーで作成
        S->>Q: ReminderJobをEnqueue
        S->>D: 次回実行日時へ更新
    end
    W->>Q: Dequeue
    W->>D: 送信済み確認
    W->>L: Push Message
    W->>D: sentへ更新
    W->>Q: Delete Message
```

## 6. 外部インターフェース

### HTTP

| Method | Path | 用途 | 正常応答 |
|---|---|---|---|
| POST | `/callback` | LINE Webhook受信 | `200 {"status":"ok"}` |
| GET | `/image/{userID}` | 推し画像取得 | `200 image/*` |

`/callback` はLINE署名が不正な場合400を返す。AI処理はWebhook応答後に非同期で行い、LINE側のタイムアウトを避ける。

### Queueメッセージ

```json
{
  "notificationId": 123,
  "lineUserId": "Uxxxxxxxx",
  "oshi": "推し名",
  "imageUrl": "https://example/image/Uxxxxxxxx",
  "message": "推し名からのメッセージ：\n筋トレの時間だよ。頑張ろう！"
}
```

## 7. 環境構成

| 項目 | local | production |
|---|---|---|
| 設定 | `.env.local` | Container Apps Secrets / GitHub Environment Secrets |
| Blob / Queue | Azurite 10000 / 10001 | Azure Storage Account |
| Table Storage | 使用しない | 作成しない |
| DB | SQL Server 2022 container | Azure SQL Database |
| 実行 | `go run ./cmd/...` | Azure Container Apps |
| インフラ | Docker Compose | Terraform |

## 8. 非機能要件

- 秘密値をGitへ保存しない。production秘密値はGitHub Environment SecretsからTerraformへ渡す。
- Queueはat-least-once配信を前提とし、通知IDの状態確認で二重送信を防止する。
- スケジュール日時はDBではUTC、入力・次回計算はユーザー設定タイムゾーンで扱う。
- Blob Containerはprivateとし、画像はAPI経由で返す。
- APIは1〜3、Workerは1〜3、Schedulerは1レプリカで稼働する。
- CIでformat、lint、race test、vet、build、Terraform検証、コンテナbuildを実施する。

## 9. 制約

- LINE Push MessageはMessaging APIの利用条件・月間通数上限に従う。
- 初期実装の会話Agent状態はプロセスメモリ上にあるため、API再起動後は再初期化が必要となる。ユーザープロファイルと通知予定はDBに保持される。
- Schedulerは1レプリカを前提とする。多重化する場合はDBロックによるclaim処理を追加する。
