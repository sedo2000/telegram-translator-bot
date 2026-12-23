# ViSora AI

ViSora is a Telegram-first multilingual communication assistant. Milestone 1 focuses on a stable webhook, automatic language detection, text translation, persistent user preferences/history, and invitation-based conversation relay.

## Implemented in this milestone
- Telegram webhook with optional TELEGRAM_WEBHOOK_SECRET validation.
- /start, /newchat, /join CODE, /endchat, /lang, /history, /clearhistory.
- Script-based automatic language detection for common writing systems.
- Best-effort text translation through Google's public endpoint with MyMemory fallback.
- Persistent user profiles, bounded history, and conversation state using Upstash Redis REST.
- One-to-one and small-group relay conversations (up to 8 participants).
- Honest status messages for media types whose OCR/transcription pipeline is not yet connected.

## Environment
Required: TELEGRAM_BOT_TOKEN, UPSTASH_REDIS_REST_URL, UPSTASH_REDIS_REST_TOKEN.
Recommended: TELEGRAM_WEBHOOK_SECRET, TELEGRAM_BOT_USERNAME.
WEBHOOK_URL and TELEGRAM_ADMIN_ID are retained as deployment/operations settings.

Never commit secrets. The connected Supabase project named connectx belongs to a different bot; this rebuild deliberately does not modify or reuse it.

## Limitations
Image OCR, document extraction, audio transcription, video subtitles, AI writing, workspaces, payments, and admin analytics are planned but not active in this milestone. Do not interpret menu labels or roadmap entries as shipped functionality.
