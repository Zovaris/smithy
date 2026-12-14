### Details

- TK-242. The live channel no longer takes the token in the URL (`/v1/live?token=`). The daemon answers it 401, and the web app no longer falls back to it. The live channel takes a ticket from `POST /v1/live/ticket` (ADR 0022), or the `Authorization` header. A daemon from before v0.30 or a client that still sends `?token=` must be updated.
