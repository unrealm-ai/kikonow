---
title: "دليل الاستضافة الذاتية والنشر الإنتاجي"
seoTitle: "دليل الاستضافة الذاتية والنشر الإنتاجي (Docker / Nginx / متغيرات البيئة)"
description: "مرجع النشر الإنتاجي للاستضافة الذاتية لـ KIKO (KIKONOW، kikoteam.com): بنية الحاويات الثلاث، وحجب المسارات الداخلية الإلزامي في Nginx، ومتغيرات البيئة الأساسية، والترقيات المتدرجة، وقائمة النسخ الاحتياطي."
directAnswer: "يعمل النشر الإنتاجي لـ KIKO (KIKONOW، kikoteam.com) عبر ثلاث صور حاويات (backend وevent-hub وagent-engine) بالإضافة إلى PostgreSQL 18+. اعرض نطاق HTTPS واحدًا فقط يشير إلى backend:8080، واحجب مسار /api/internal/v1/ وجميع مسارات /mcp/* الداخلية الستة برمز HTTP 403 عند الوكيل العكسي، وعطّل سجلات الوصول لمسار /tasks/ لمنع تسرب رموز الوصول."
category: deployment
order: 1
updatedAt: "2026-12-06"
publishedAt: "2026-12-06"
translationKey: self-hosted-deployment
tags: ["الاستضافة الذاتية", "النشر", "Docker", "Nginx", "PostgreSQL"]
keywords: ["نشر KIKO", "الاستضافة الذاتية لموظف ذكاء اصطناعي مفتوح المصدر", "نشر خاص للعامل الرقمي", "KIKONOW Docker"]
related:
  - /ar/docs/quickstart/
  - /ar/docs/security-governance/
  - /ar/blog/openclaw-vs-kiko-cloud/
faq:
  - q: "أي من الخدمات الثلاث يمكن توسعتها أفقيًا عبر عدة نسخ متماثلة؟"
    a: "يمكن توسعة كل من backend (خدمة HTTP/SSE عديمة الحالة وأصول الويب الثابتة) وagent-engine (تنفيذ الجلسات؛ مع تعيين KIKO_ENGINE_HOST_ID فريد وثابت لكل نسخة) أفقيًا عبر عدة نسخ. أما event-hub فيعمل بنموذج نشط-احتياطي شامل — ويمكنك تشغيل نسخ احتياطية ساخنة لتتولى أقفال PostgreSQL Advisory Locks انتخاب القائد النشط تلقائيًا."
  - q: "إذا فعّلت التخزين الكائني المتوافق مع S3، فهل أظل بحاجة إلى وحدة تخزين محلية مشتركة؟"
    a: "نعم. يخزّن S3 (المفعّل عبر KIKO_STORAGE_S3_*) أصول Skills غير القابلة للتعديل وإصدارات ملفات المخرجات المثبّتة. بينما لا تزال مجلدات عمل الصندوق الرملي وسجلات الجلسات الأصلية تتطلب نظام ملفات POSIX، لذلك يجب في عمليات النشر الإنتاجية متعددة النسخ تركيب وحدة التخزين الدائمة نفسها الداعمة للأقفال على المسار /mnt/kikonow لكل من backend وagent-engine."
  - q: "ما هو الترتيب الموصى به عند الترقية إلى إصدار جديد؟"
    a: "أولًا، خذ نسخة احتياطية من PostgreSQL وملف .env ووحدات التخزين الدائمة. ثانيًا، أوقف نسخة event-hub القديمة بسلاسة (لتحرير قفل Advisory Lock الخاص بها) وشغّل الإصدار الجديد لتطبيق ترحيلات SQL تلقائيًا. ثالثًا، نفّذ مهمة backend sync-catalog لمرة واحدة لتحديث عناصر الكتالوج المدمجة. وأخيرًا، حدّث backend وagent-engine بالتدريج (مع استخدام stop_grace_period لا تقل عن 90 ثانية)."
---

يلخّص هذا الدليل مرجع النشر في المستودع ضمن [docs/deployment.md](https://github.com/unrealm-ai/kikonow/blob/main/docs/deployment.md) لفرق الهندسة والتشغيل التي تنشر **KIKO (KIKONOW، `kikoteam.com`)** في بيئة الإنتاج على خوادم مخصصة أو شبكات مؤسسية خاصة.

## 1. بنية الحاويات لبيئة الإنتاج

| الخدمة | صورة الحاوية | المنافذ الافتراضية | نموذج التوسع | المسؤوليات |
| :--- | :--- | :--- | :--- | :--- |
| `backend` | `ghcr.io/unrealm-ai/kikonow/backend` | `8080` | **قابل للتوسع الأفقي** | نقطة الدخول العامة الوحيدة لحركة المرور (API وSSE وحزمة الويب الثابتة و`/docs` و`/blog` و`/healthz` و`/readyz`) |
| `event-hub` | `ghcr.io/unrealm-ai/kikonow/event-hub` | `8081` (الفحوصات) / `8082` (داخلي) | **نشط-احتياطي شامل** | انتخاب القائد عبر PostgreSQL Advisory Lock؛ تنفيذ ترحيلات قاعدة البيانات تلقائيًا، والحفاظ على الاتصالات الصادرة لقنوات المراسلة الفورية، وجدولة مشغّلات Cron |
| `agent-engine` | `ghcr.io/unrealm-ai/kikonow/agent-engine` | `8083` (فحص محلي) | **قابل للتوسع الأفقي** | يتطلب معرّف `KIKO_ENGINE_HOST_ID` فريدًا وثابتًا؛ يضبط عدد الجلسات المتزامنة لكل مضيف عبر `KIKO_ENGINE_CAPACITY` (الافتراضي `100`) |
| `postgres` | `postgres:18.7` | `5432` | توافر عالٍ أساسي-نسخة / PG مُدار | يخزّن حقائق المجال وإصدارات الإعدادات ومراجع بيانات الاعتماد المشفّرة وأحداث الجلسات الموثوقة |

عند الترقية من PostgreSQL 16، أوقف عمليات الكتابة واحتفظ بنسخة احتياطية من قاعدة البيانات والإعدادات والتخزين الدائم. استعد نسخة قاعدة البيانات على وحدة تخزين جديدة لـ PostgreSQL 18 مثبّتة في `/var/lib/postgresql`. احتفظ بالوحدة القديمة للرجوع إليها عند الحاجة. عند اكتشاف الوحدة القديمة، يخرج `./start.sh` قبل إيقاف الخدمات الحالية.

> [!CAUTION]
> **لا تعرض أبدًا منافذ `event-hub` أو `agent-engine` أو `postgres` على الإنترنت العام.** وجّه نطاق HTTPS عامًا واحدًا فقط إلى `backend:8080`.

## 2. الوكيل العكسي Nginx وحجب المسارات الداخلية الإلزامي

بما أن `backend:8080` يخدم المسارات العامة ونقاط الاتصال الداخلية بين الخدمات معًا، **يجب أن يُرجِع الوكيل العكسي العام رمز HTTP `403` للبادئات التالية**:

- `/api/internal/v1/`
- `/mcp/task-delegation`
- `/mcp/platform-plugins/`
- `/mcp/task-space-history`
- `/mcp/task-progress`
- `/mcp/human-confirmations/`
- `/mcp/work-items/`

مثال مرجعي لكتلة خادم Nginx:

```nginx
server {
    listen 443 ssl http2;
    server_name kiko.example.com;

    # 1. Block public access to internal collaboration APIs and internal MCP endpoints
    location ~ ^/(api/internal/v1|mcp/(task-delegation|task-space-history|task-progress|human-confirmations|work-items|platform-plugins))(/|$) {
        return 403;
    }

    # 2. /tasks/<token> carries a bearer token — never log raw URIs or error details
    location ^~ /tasks/ {
        access_log off;
        error_log /dev/null crit;
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_cache off;
    }

    # 3. Disable buffering for real-time SSE event streams
    location ~ ^/api/v1/.*/events/stream$ {
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
    }

    # 4. All other public routes (SPA workbench, /docs/, /blog/, /llms.txt, etc.)
    location / {
        proxy_pass http://kiko_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        client_max_body_size 100m;
    }
}
```

## 3. مرجع متغيرات البيئة الأساسية

| المتغير | الخدمة/الخدمات | إلزامي | الوصف |
| :--- | :--- | :---: | :--- |
| `DATABASE_URL` | `backend` / `agent-engine` | نعم | سلسلة اتصال PostgreSQL 18+ DSN (يستخدم `event-hub` المتغير `EVENT_HUB_DATABASE_URL`) |
| `KIKO_AUTH_SECRET` | `backend` | نعم | مفتاح عشوائي عالي الإنتروبيا (**32 بايت فأكثر**) لتوقيع الجلسات وتشفير بيانات الاعتماد في قاعدة البيانات؛ **لا تقم بتدويره عشوائيًا بعد التهيئة** |
| `KIKO_PUBLIC_ORIGIN` | `backend` | نعم | أصل المتصفح الخارجي (مثل `https://kiko.example.com` دون شرطة `/` في النهاية) |
| `KIKO_ENGINE_TOKEN` | `backend` / `agent-engine` | نعم | رمز مصادقة داخلي مشترك (**32 بايت فأكثر**، ويجب أن يتطابق في الخدمتين) |
| `KIKO_HUB_TOKEN` | `backend` / `event-hub` | نعم | رمز مصادقة داخلي مشترك (**32 بايت فأكثر**، ويجب أن يتطابق في الخدمتين) |
| `KIKO_STORAGE_LOCAL_ROOT` | `backend` / `agent-engine` | لا | المجلد الجذري للتخزين الدائم (الافتراضي داخل الحاوية: `/mnt/kikonow`) |
| `KIKO_STORAGE_S3_*` | `backend` / `agent-engine` | لا | تعيين أي متغير منها يفعّل التخزين المتوافق مع S3؛ ويفشل الإقلاع فورًا عند نقص الإعداد (دون رجوع صامت للقرص المحلي) |
| `KIKO_TRUSTED_PROXY_CIDRS` | `backend` | لا | الشبكات الفرعية الموثوقة للوكيل العكسي (نطاقات CIDR مفصولة بفواصل) |
| `KIKO_MCP_PRIVATE_CIDRS` | `backend` | لا | للاستيراد القديم فقط. بعد التهيئة، أدِر وصول MCP للشبكات الخاصة من إدارة المنصة > التكاملات؛ ولا يتطلب ذلك إعادة تشغيل |
| `KIKO_ALLOW_HTTP_IP_ORIGIN` | `backend` | لا | عيّنه صراحةً إلى `true` فقط للوصول عبر HTTP عادي وعنوان IP ضمن شبكات خاصة موثوقة |

## 4. الأصول الثلاثة الأساسية للنسخ الاحتياطي (التعافي من الكوارث والترقيات)

1. **نسخة احتياطية كاملة من PostgreSQL** (عبر `pg_dump` أو لقطة وحدة تخزين متسقة)؛
2. **ملفات الإعداد والأسرار**: ملف `.env` (خصوصًا `KIKO_AUTH_SECRET`) ومجلد `.kiko-local/`؛
3. **التخزين الدائم ومخزن الكائنات**: `KIKO_STORAGE_LOCAL_ROOT` (ملفات المشاريع وسجلات الجلسات وإيصالات الرفع) إلى جانب حزم Skills غير القابلة للتعديل والمخرجات سواء على التخزين المحلي أو S3.
