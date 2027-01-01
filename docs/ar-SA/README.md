<h1 align="center" dir="ltr">
  <a href="https://www.kikoteam.com/?lang=ar"><img src="../../web/public/brand/mark.svg" alt="KIKO" height="40" valign="middle" /></a>&nbsp; KIKO · KIKONOW
</h1>

<p align="center" dir="rtl">
  منصة مفتوحة المصدر وقابلة للاستضافة الذاتية لموظفي الذكاء الاصطناعي للمؤسسات: بيئات تشغيل سحابية معزولة (Harness)، ومتابعة استباقية للمهام طويلة الأمد، وتكامل بنقرة واحدة مع أنظمة ERP وCRM وتطبيقات المراسلة المؤسسية.
</p>

<p align="center" dir="ltr">
  <a href="https://github.com/unrealm-ai/kikonow/stargazers"><img src="https://img.shields.io/github/stars/unrealm-ai/kikonow?style=flat&amp;label=%E2%98%85&amp;color=159F73" alt="GitHub Stars" /></a>
  <a href="https://github.com/unrealm-ai/kikonow/actions/workflows/images.yml"><img src="https://img.shields.io/github/actions/workflow/status/unrealm-ai/kikonow/images.yml?style=flat&amp;label=images&amp;logo=githubactions&amp;logoColor=white" alt="Container Images CI" /></a>
  <a href="../../LICENSE"><img src="https://img.shields.io/badge/license-Apache_2.0_with_Conditions-159F73?style=flat" alt="License: Apache 2.0 with Conditions" /></a>
  <a href="../../backend/go.mod"><img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat&amp;logo=go&amp;logoColor=white" alt="Go 1.27+" /></a>
  <a href="../../web/package.json"><img src="https://img.shields.io/badge/Vue-3.5-4FC08D?style=flat&amp;logo=vuedotjs&amp;logoColor=white" alt="Vue 3.5" /></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux%20%7C%20Docker-24292F?style=flat" alt="Supported platforms: macOS, Linux, Docker" />
</p>

<p align="center" dir="ltr">
  <a href="../../README.md">English</a> ·
  <a href="../zh-CN/README.md">简体中文</a> ·
  <a href="../zh-TW/README.md">繁體中文</a> ·
  <a href="../ja-JP/README.md">日本語</a> ·
  <a href="../ko-KR/README.md">한국어</a> ·
  <b>العربية</b> ·
  <a href="../vi-VN/README.md">Tiếng Việt</a>
</p>

<p align="center" dir="rtl">
  <a href="https://www.kikoteam.com/?lang=ar">تجربة السحابة</a> ·
  <a href="#البدء-السريع">البدء السريع</a> ·
  <a href="https://www.kikoteam.com/ar/templates/">القوالب</a> ·
  <a href="https://www.kikoteam.com/ar/docs/">التوثيق</a> ·
  <a href="../deployment.md">دليل النشر</a> ·
  <a href="https://github.com/unrealm-ai/kikonow/issues">المشكلات (Issues)</a>
</p>

<p align="center">
  <img src="../assets/readme/preview-carousel-en.webp" alt="معاينة واجهة KIKONOW: الصفحة الرئيسية الموحدة لتكليف المهام، ومساحة عمل الصندوق الرملي السحابي، وموافقات المهام طويلة الأمد، وساحة موظفي الذكاء الاصطناعي، وإضافات MCP المؤسسية، وحزم الصلاحيات حسب السياق، وقنوات المراسلة المؤسسية المتعددة" width="100%" />
</p>

<div dir="rtl">

## القدرات الرئيسية

| القدرة | نظرة عامة | التوثيق |
| --- | --- | --- |
| **صندوق رمل سحابي لـ Harness** | عزل مؤسسي آمن وموثوق لبيئات Harness يعمل سحابيًا على مدار الساعة دون الحاجة إلى ربط حاسوب عمل شخصي | [المفاهيم الأساسية](https://www.kikoteam.com/ar/docs/core-concepts/) · [أوضاع التنفيذ](../../sandbox-runner/docs/execution-modes.md) |
| **محركات Harness مدمجة متعددة** | دعم أصيل لأبرز محركات Harness بما يشمل Pi وCodex وClaude Code وAGY وWorkBuddy | [محركات Harness المدمجة](../../agent-engine/docs/builtin-claude-code.md) · [Skills وMCP](https://www.kikoteam.com/ar/docs/skills-and-mcp/) |
| **دفع المهام طويلة الأمد استباقيًا** | استخدام بطاقات المهام للتسليم والمتابعة المستمرة لإنجاز الأعمال الممتدة عبر عدة أيام وفرق وأنظمة | [الموافقة البشرية (Human-in-the-Loop)](https://www.kikoteam.com/ar/docs/human-in-the-loop/) · [دليل التعاون](../guides/channels-and-collaboration.md) |
| **تكامل متعدد مع تطبيقات المراسلة المؤسسية** | تكامل أصيل مع Feishu (Lark) وDingTalk وWeCom وغيرها عبر اتصالات دائمة للرسائل الخاصة والمجموعات والتنسيق عبر المجموعات | [قنوات المراسلة](https://www.kikoteam.com/ar/docs/im-channels/) · [دليل القنوات](../guides/channels-and-collaboration.md) |
| **حلول قطاعية جاهزة للاستخدام** | قوالب أدوار جاهزة لتشغيل الأعمال والمحتوى ومتابعة المبيعات والتطوير الهندسي والتجارة الإلكترونية | [القوالب](https://www.kikoteam.com/ar/templates/) · [دليل القدرات](../guides/employees-and-capabilities.md) |
| **صلاحيات حسب السياق وحدود الأدوات** | تحديد حزم قدرات الموظف بشكل مستقل للرسائل الخاصة والمجموعات والمشغّلات، مع إعادة تشغيل كاملة لسجل التتبع (Trace) | [الأمان والحوكمة](https://www.kikoteam.com/ar/docs/security-governance/) · [SECURITY.md](../../SECURITY.md) |

## البدء السريع

### الخيار 1: التشغيل المحلي (macOS / Linux)

<div dir="ltr">

```bash
git clone https://github.com/unrealm-ai/kikonow.git
cd kikonow
./start.sh
```

</div>

### الخيار 2: النشر على الخادم

<div dir="ltr">

```bash
./start.sh --host
```

</div>

<details>
<summary>أوامر <code>./start.sh</code> الشائعة وتفاصيل النشر وقائمة صور GHCR</summary>

| الأمر | الوصف |
| --- | --- |
| `./start.sh` / `./start.sh up` | سحب أحدث إصدار تم التحقق منه وتشغيله |
| `./start.sh --version v1.2.3` | تثبيت التشغيل على وسم إصدار محدد أو معرّف Git SHA كامل |
| `./start.sh --host` | التشغيل بوضع الخادم (تسجيل يدوي للمسؤول مع صندوق رمل Podman) |
| `./start.sh up --build` | بناء الصور محليًا من الشيفرة المصدرية لأغراض التطوير |
| `./start.sh status` | عرض حالة الحاويات وفحوصات الجاهزية الصحية |
| `./start.sh logs` | عرض رموز الخروج وحالة OOM وعدد مرات إعادة التشغيل وتصنيفات الأخطاء وسجلات الخدمات |
| `./start.sh down` | إيقاف الحاويات مع الاحتفاظ بوحدة تخزين قاعدة البيانات ومجلد البيانات `~/.kiko` |

**صور GHCR متعددة المعماريات (`linux/amd64` + `linux/arm64`):**

| الصورة | المحتوى |
| --- | --- |
| `ghcr.io/unrealm-ai/kikonow/backend` | خدمة Backend والأصول الثابتة المجمّعة لواجهة الويب |
| `ghcr.io/unrealm-ai/kikonow/event-hub` | خدمة Event Hub وترحيلات PostgreSQL المدمجة |
| `ghcr.io/unrealm-ai/kikonow/agent-engine` | محرك Agent Engine وبيئات تشغيل Pi / Codex / Claude Code وأداة `kiko` CLI وPodman دون صلاحيات الجذر وSandbox Runner |
| `ghcr.io/unrealm-ai/kikonow/sandbox` | صورة مستقلة لـ Sandbox Runner وbuiltin-mcp لوضع Podman |
| `ghcr.io/unrealm-ai/kikonow/xhs-runtime` | صورة اختيارية لبيئة تشغيل Xiaohongshu (تُشغّل عند الطلب) |

تفاصيل وسوم الإصدار والنشر متاحة في [docs/spec/tagged-multiarch-release.md](../spec/tagged-multiarch-release.md).

</details>

---

## البنية المعمارية

![مخطط البنية المعمارية لمنصة KIKONOW](../architecture/assets/architecture-en.png)

> المزيد من وثائق التصميم: [نظرة عامة على البنية المعمارية](../architecture/README.md) · [نموذج المجال](../architecture/domain-model.md) · [دورة حياة المحادثة](../architecture/conversation-lifecycle.md) · [حالة الميزات وخارطة الطريق](../README.md#功能状态)

---

## المجتمع والدعم

- **الروابط**: [kikoteam.com](https://www.kikoteam.com/?lang=ar) · [التوثيق عبر الإنترنت](https://www.kikoteam.com/ar/docs/) · [المدونة](https://www.kikoteam.com/ar/blog/) · [فهرس وثائق المستودع](../README.md) · [برنامج Angel للمؤسسات](https://www.kikoteam.com/ar/angel/)
- **الملاحظات والبلاغات**: يرجى فتح تقارير الأخطاء أو طلبات الميزات عبر **[GitHub Issues](https://github.com/unrealm-ai/kikonow/issues)**.
- **مجموعة المستخدمين**: امسح الرمز أدناه باستخدام WeChat أو WeCom للانضمام إلى **مجموعة مستخدمي KIKONOW الرسمية 1** (يمكن للنسخ المستضافة ذاتيًا تخصيص رمز QR ومعلومات التواصل من **إدارة المنصة / إعدادات الموقع**).

<details>
<summary>عرض رمز QR لمجموعة مستخدمي KIKONOW الرسمية</summary>

<p align="center">
  <img src="../../web/public/brand/community-group-qr.jpg" alt="مجموعة مستخدمي KIKONOW الرسمية 1 (امسح عبر WeChat أو WeCom)" width="260" />
</p>

</details>

</div>

<p align="center" dir="ltr">
  <a href="https://github.com/unrealm-ai/kikonow/graphs/contributors">
    <img src="https://contrib.rocks/image?repo=unrealm-ai/kikonow" alt="المساهمون في KIKONOW" />
  </a>
</p>

<p align="center" dir="ltr">
  <a href="https://star-history.com/#unrealm-ai/kikonow&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date&theme=dark" />
      <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" />
      <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=unrealm-ai/kikonow&type=Date" width="840" />
    </picture>
  </a>
</p>

<div dir="rtl">

## الترخيص

يُصدر هذا المشروع بموجب **[ترخيص KIKO المفتوح المصدر (Apache License 2.0 مع شروط تجارية إضافية)](../../LICENSE)**. يُسمح مجانًا بالاستخدام للتعلّم الشخصي والبحث، والاستضافة الذاتية داخل المؤسسة، والنشر الخاص للاستخدام الداخلي لعميل واحد. يتطلب تشغيل هذا المشروع أو الأعمال المشتقة منه كخدمة SaaS متعددة المستأجرين أو سحابة مُدارة، أو إزالة أو تعديل العلامة التجارية `KIKO` (`KIKONOW`) وإشعارات حقوق النشر، الحصول على تفويض خطي مسبق. راجع [NOTICE](../../NOTICE) للاطلاع على إسنادات الأطراف الثالثة.

</div>
