# بحث مرجعي من المصادر الرسمية الموثوقة — الأولوية (5): تهيئة النشر والتشغيل واسع النطاق (`Go Modules / Workspaces`, `Distributed Reliability`, `Load Testing`)

> [!NOTE]
> **وثيقة بحث مؤرشفة (منتهية):** هذا البحث التمهيدي أُنجز واستُخدم كمرجع لمرحلة التنفيذ المقابلة. الخطة المنفذة: [../../archive/plans/P13-production-operations-and-modular-deploy.md](../../archive/plans/P13-production-operations-and-modular-deploy.md)، ودليل الإغلاق: [../../ard/P13-completion-report.md](../../ard/P13-completion-report.md). للحالة الحالية المعتمدة راجع [../../CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md).

- **تاريخ الإعداد:** 2026-12-03
- **الأولوية المستهدفة:** الأولوية رقم (5) في [POST_P8_EVALUATION_REVIEW_AR.md](./POST_P8_EVALUATION_REVIEW_AR.md)
- **الملفات المعنية في المشروع:**
  - [go.mod](../../../go.mod)
  - [internal/reliability/retry.go](../../../internal/reliability/retry.go)
  - [internal/observability/](../../../internal/observability/)
- **امتداد مرجعي في المشروع:** يبني على [RELIABILITY_AND_RECOVERY_OFFICIAL_RESEARCH_AR.md](../../analysis/RELIABILITY_AND_RECOVERY_OFFICIAL_RESEARCH_AR.md) ويعالج فجوات التشغيل متعدد النسخ وبناء CI/CD.

---

## 1. الخلاصة التنفيذية

تغطي الأولوية الخامسة ثلاث قضايا تشغيلية وهندسية متبقية بعد `P8`:

1. **الاعتماد المحلي في `go.mod`:** وجود `replace github.com/osmai4603-collab/accounting_engine => ../accountant_engine` يربط بناء المشروع بمسار مجاور محلي، وهو غير مناسب لبناء `CI/CD` مستقل أو نشر حاويات منفصلة.
2. **محلية عدادات الاعتمادية:** `RetryBudget` و`CircuitBreaker` في [internal/reliability/retry.go](../../../internal/reliability/retry.go) يعملان بذاكرة كل عملية `Worker` على حدة، ما يعني انقسام الميزانية ودائرة الحماية عند تشغيل عدة نسخ (`Replicas`).
3. **إثبات الجاهزية تحت الضغط والتعافي:** الحاجة لاختبارات ضغط طويلة الأمد (`Soak / Load Tests`) ومحاكاة الأعطال (`Fault Injection`) لقياس سلوك الـ `Lease` وتراكم `Outbox` و`DLQ`.

---

## 2. المحور الأول: فك الاعتماد المحلي للمحرك في `Go`

### 2.1 التأصيل من المصادر الرسمية الموثوقة

- **Go Modules Reference (`go.dev/ref/mod`) — `replace` directive:**
  - تنص الوثائق الرسمية على أن توجيه `replace` إلى مسار ملفات محلي (`=> ../accountant_engine`) يُعد **تهيئة تطوير محلية**؛ ولا يُنقل تلقائياً عند استهلاك الوحدة كاعتماد خارجي، ويفشل في بيئات البناء المعزولة ما لم يُنسخ المستودع المجاور في البنية نفسها.
- **Go Workspaces (`go.dev/doc/tutorial/workspaces` — `go.work`):**
  - منذ `Go 1.18+`، الحل القياسي الرسمي للتطوير المتوازي على مستودعين متجاورين هو استخدام ملف **`go.work` محلي غير مُلتزم في Git** (يُضاف إلى `.gitignore`) يحتوي:

    ```text
    go 1.26.0
    use (
        .
        ../accountant_engine
    )
    ```

  - بهذه الطريقة، يبقى `go.mod` نظيفاً ومعتمداً على **إصدار موسوم (`Versioned Tag`, مثل `v0.x.y`)** في المستودع الرسمي (أو سجل حزم خاص)، بحيث تعمل بيئة `CI/CD` وحاويات الإنتاج ببناء قابل للتكرار (`Reproducible Build`)، بينما يستمر المطور محلياً في التعديل المتزامن عبر `go.work`.

---

## 3. المحور الثاني: الاعتمادية في البيئة متعددة النسخ (`Multi-Replica Workers`)

### 3.1 التأصيل من المصادر الرسمية الموثوقة

- **Google SRE Book — *Addressing Cascading Failures* (`Retry Budgets`):**
  - يُعرّف **ميزانية إعادة المحاولة (`Retry Budget`)** بأنها حد أقصى لنسبة أو حجم محاولات الإعادة مقارنة بالطلبات الأصلية لحماية الخدمة الخلفية (`accountant_engine`) من **عواصف الإعادة (`Retry Storms`)** أثناء تعافيها أو تعطلها.
  - عند تشغيل `N` نسخ من `cmd/worker`، فإن وجود ميزانية محلية مستقلة لكل نسخة قد يضاعف الحمل على المحرك `N` مرات إذا لم تُضبط الميزانية نسبةً لعدد النسخ أو تُجمع في مخزن مشترك.
- **Microsoft Azure Architecture Center — *Circuit Breaker Pattern*:**
  - يوضح أن دوائر الحماية (`Circuit Breaker`) يمكن أن تكون **محلية للعملية** (أبسط وأسرع ولا تضيف نقطة فشل مركزية) أو **مشتركة عبر مخزن حالة موزّع** (مثل PostgreSQL Advisory/State أو Redis) عندما يكون الهدف حماية مورد وحيد مشترك (`accountant_engine`) من ضغط متزامن عبر عشرات النسخ.
- **القرار التشغيلي الموصى به:**
  - إما إبقاء `CircuitBreaker` و`RetryBudget` محليين مع توثيق معادلة التحجيم (`Per-Replica Limit = GlobalLimit / MaxReplicas`) ومراقبتهما عبر مقاييس موحدة، أو نقل عداد `RetryBudget` (أو إشارات فتح الدائرة) إلى مخزن مشترك منخفض الكلفة إذا زاد عدد نسخ الـ `Worker`.

---

## 4. المحور الثالث: القياس واختبارات الضغط والتعافي (`Observability & Chaos/Load Testing`)

### 4.1 التأصيل من المصادر الرسمية الموثوقة

- **OpenTelemetry Specification (CNCF):**
  - تصدير مقاييس (`Metrics`: زمن المعالجة، عمق `Inbox / Outbox / DLQ`، حالات `CircuitBreaker`، نسبة نجاح المطابقة) وتتبع موزّع (`Distributed Tracing` عبر `traceparent` وفق `W3C Trace Context`) يربط `cmd/api` بـ `cmd/worker` و`accountant_engine`.
- **Google SRE Book — *Testing for Reliability*:**
  - توصي منهجية SRE بإجراء **اختبارات التحمل الطويلة (`Soak Tests`)** و**حقن الأعطال (`Fault Injection`)** للتحقق من:
    - انتهاء صلاحية `Lease` أثناء استجابة بطيئة من المحرك والتأكد من فعالية `Fencing Token`.
    - توقف `accountant_engine` لفترات ممتدة وعودته دون تسرب أو تكرار قيود.
    - تصريف تراكمات `Outbox` و`DLQ` وإعادة التشغيل (`Replay`) تحت حمل مرتفع.

---

## 5. المراجع الرسمية المعتمدة

1. **The Go Programming Language Documentation** — *Go Modules Reference (`go.mod` `replace`)* & *Go Workspaces Tutorial (`go.work`)*.
2. **Google SRE Book** — *Addressing Cascading Failures (Retry Budgets, Exponential Backoff with Jitter)* & *Testing for Reliability*.
3. **Microsoft Azure Architecture Center** — *Circuit Breaker Pattern*.
4. **OpenTelemetry & W3C Trace Context Specifications** — *Distributed Tracing and Metrics Instrumentation*.
