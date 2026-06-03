# report_share

高専・大学向けレポート共有 Web アプリケーション。

## 起動方法

```bash
# 1. 環境変数ファイルを用意
cp backend/.env.example backend/.env
cp frontend/.env.example frontend/.env

# 2. 起動（初回はイメージビルドあり）
docker compose up --build

# バックグラウンド起動
docker compose up --build -d
```

- フロントエンド: http://localhost:3000
- バックエンド API: http://localhost:8080

## 停止

```bash
docker compose down
```

## 技術スタック

- **バックエンド**: Go (Gin)
- **フロントエンド**: Next.js
- **データベース**: PostgreSQL 16
