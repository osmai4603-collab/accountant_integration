# تفاصيل المرحلة `P13` — تهيئة النشر والتشغيل واسع النطاق (`Modular Build`, `Distributed Reliability`, `Load Testing`)

- **الحالة:** مقترحة للتنفيذ (ما بعد `P8`)
- **المرجع البحثي:** [P5_PRODUCTION_OPERATIONS_AND_MODULAR_DEPLOY_OFFICIAL_RESEARCH_AR.md](../analysis/P5_PRODUCTION_OPERATIONS_AND_MODULAR_DEPLOY_OFFICIAL_RESEARCH_AR.md)
- **هدف المرحلة:** جعل بناء ونشر `accountant_integration` مستقلاً وقابلاً للتكرار في `CI/CD`، ومواءمة آليات الاعتمادية لتشغيل عدة نسخ `Worker`، وإثبات الجاهزية التشغيلية عبر المقاييس واختبارات الضغط والتعافي.
- **الاعتماد على المرحلة السابقة:** `P8` (معتمدة).

---

## `P13-01` — فك الاعتماد المحلي في `go.mod` وتنظيم البناء عبر `Go Workspaces` / إصدارات المحرك

1. **المشكلة التي تحلها:** يحتوي [go.mod](../../go.mod) على `replace github.com/osmai4603-collab/accounting_engine => ../accountant_engine`، مما يمنع بناء المشروع في بيئة `CI/CD` نظيفة أو حاوية معزولة دون وجود المستودع المجاور في مسار ثابت.
2. **الهدف الذي تحققه:** فصل اعتماد الإنتاج في `go.mod` إلى إصدار موسوم (`Versioned Tag`) قابل للبناء في `CI/CD`، مع إتاحة التطوير المحلي المتوازي عبر `go.work` غير مُلتزم في Git.
3. **نطاق المهمة:**
   - *داخل النطاق:* `go.mod`، `.gitignore`، توثيق البناء في `README.md`، وملف/تعليمات `CI`.
   - *خارج النطاق:* تعديل الكود البرمجي داخل `accountant_engine`.
4. **خطوات التنفيذ:**
   1. اعتماد إصدار موسوم (`vX.Y.Z`) في مستودع `accountant_engine` (أو تهيئة `GOPRIVATE` / سجل الوحدات الداخلي).
   2. إزالة سطر `replace` المحلي من `go.mod` وتثبيت الإصدار الرسمي المطلوب من `accounting_engine`.
   3. إضافة `go.work` و`go.work.sum` إلى `.gitignore` وتوثيق استخدام `go work init . ../accountant_engine` للمطورين محلياً عند الحاجة للتعديل المتزامن.
   4. التحقق من نجاح `go build ./...` و`go test ./...` في مجلد معزول لا يعتمد على المسار النسبي `../accountant_engine`.
5. **الاعتماديات:** تنسيق إصدار من مستودع `accountant_engine`.
6. **معايير القبول:**
   - [ ] خلو `go.mod` من أي `replace` يشير لمسار ملفات محلي.
   - [ ] نجاح البناء والاختبار في بيئة `CI` أو حاوية نظيفة معزولة.

---

## `P13-02` — مواءمة الاعتمادية متعددة النسخ، المقاييس، واختبارات الضغط والتعافي (`Soak & Fault Injection`)

1. **المشكلة التي تحلها:** عدادات `RetryBudget` و`CircuitBreaker` في [internal/reliability/retry.go](../../internal/reliability/retry.go) محلية لكل عملية `Worker`، كما لم تُنفَّذ اختبارات ضغط طويلة الأمد وحقن أعطال تغطي انتهاء الـ `Lease` وتراكم `Outbox/DLQ` تحت الحمل.
2. **الهدف الذي تحققه:** توثيق/ترقية سلوك الاعتمادية في التشغيل متعدد النسخ، وتصدير مؤشرات التشغيل (`Metrics`)، وإثبات استقرار النظام تحت الضغط والأعطال المفاجئة.
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/reliability/*`، `internal/observability/*`، و`tests/integration/` (اختبارات ضغط وحقن أعطال).
   - *خارج النطاق:* تغيير قواعد المحاسبة أو عقود `UFIS`.
4. **خطوات التنفيذ:**
   1. حسم نموذج `RetryBudget` و`CircuitBreaker` متعدد النسخ:
      - توفير خيار تهيئة واضح (`Per-Replica` مع توثيق معادلة التحجيم) أو مزود حالة مشترك عبر PostgreSQL لحماية `accountant_engine` من عواصف الإعادة عبر عدة نسخ `Worker`.
   2. توسيع `internal/observability/` لتصدير مقاييس تشغيلية واضحة (معدل الاستيعاب، زمن الترحيل، عمق `Inbox / Outbox / DLQ`، حالات `CircuitBreaker`، ومطابقة `Reconciliation`) وربط `W3C Trace Context`.
   3. بناء حزمة اختبارات ضغط وحقن أعطال (`Fault Injection`) تتحقق من:
      - انتهاء `Lease` أثناء بطء المحرك ومنع التعديل المتأخر بفضل `Fencing Token`.
      - توقف `accountant_engine` وعودته، وتصريف `Outbox` و`DLQ` دون تكرار قيود.
5. **الاعتماديات:** `P8` (معتمدة).
6. **معايير القبول:**
   - [ ] إثبات عدم حدوث تكرار قيد أو تلف حالة عند انتهاء `Lease` أو قتل `Worker` فجائياً أثناء المعالجة.
   - [ ] توفر مقاييس واضحة لمراقبة `Inbox`, `Outbox`, `DLQ`, و`CircuitBreaker`.
   - [ ] نجاح `go test -race ./...` وحزمة اختبارات الضغط والتعافي الموثقة.
