# database:neon starter

Use the pooled `DATABASE_URL` for application traffic and `DATABASE_URL_UNPOOLED` for migrations. Official guidance: https://neon.com/docs/connect/connection-pooling.

This generator intentionally writes placeholders only. Copy .env.example to .env and provide your own credentials at runtime. Keep provider-specific calls behind the generated repository/provider boundary so replacing this integration does not change routes or domain services.
