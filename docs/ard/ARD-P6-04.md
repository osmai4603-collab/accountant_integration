# `ARD-P6-04` — ربط المعالجة ودورة حياة الاشتقاق

- **المهمة:** `P6-04`
- **المرحلة:** `P6`
- **تاريخ التقرير:** 2026-12-03
- **الحالة:** منفذة
- **الاعتماديات:** `P6-01` و`P6-02` و`P6-03` منفذة.
- **قرار التغيير:** نُفذ `CHG-U04` الذي وافق عليه المستخدم بتوجيهه «نفذها بالكامل» بتاريخ 2026-12-03.
- **الفرع:** `main`
- **Commit:** لم يُنشأ commit ضمن هذا العمل.

## التنفيذ

- أضيف `UFISProcessor` لقيادة `Normalize -> Validate -> Resolve identity/route -> Plan -> Derive -> Persist -> Evaluate each child -> Map eligible children -> Submit/status lookup -> Reconcile parent`.
- حمّل المسار قرارات الاشتقاق والتقييم وأوامر المحرك المحفوظة عند replay. تعاد قراءة حالة المحرك قبل أي إعادة إرسال بعد نتيجة مجهولة، ويستخدم الأمر نفسه ومفتاح idempotency نفسه.
- جرى حفظ كل تقييم قاعدة لكل مشتق مع السبب والقاعدة وإصدارها وحزمة المعرفة؛ لا يعاد تقييم القرار المحفوظ. تُحفظ حالة `NOT_APPLICABLE` لكل طفل، ولا يرسل `JournalDraft` لأي طفل `DEFERRED` أو `NOT_APPLICABLE`.
- يدعم التخطيط تصنيف `ATOMIC` أو `INDEPENDENT` ومجموعات متعددة للأب. يدعم سجل الترحيل عدة أعضاء ناتجين عن `1-to-N` لكل مشتق، ويحفظ جسم كل أمر ونسبه وإصدارات الخريطة والقاعدة قبل الإرسال.
- حدّث `PostingSetStore` الأب ومجموعة الترحيل والعضو والمشتق ومحاولة المحرك وحدث Outbox النهائي ضمن معاملة واحدة، مع compare-and-swap للإصدارات وفحص `fencing_token`. يمنع الاختبار استمرار أي جزء من التغيير عند رفض إصدار قديم.
- لأن واجهة المحرك تنفذ كل أمر منفرداً، تنفذ المجموعة `ATOMIC` كتسوية تعويضية: تثبت كل نتيجة، وتعكس القيود التي سبق ترحيلها، ثم تحفظ تقدم التعويض ليستأنف بعد توقف العامل. `ReverseEntry` يحسم النتيجة المجهولة عبر سجل القيد الأصلي ومعرّف عكسه قبل اعتماد نتيجة التعويض.
- فُعّل المسار الجديد اختيارياً بواسطة `UFIS_EVENT_TYPES`. لا يزال `Processor` يستخدم المسار القديم للأنواع غير المفعّلة؛ ويتولى مسار UFIS الأعمال التي سبق حفظ اشتقاقها أو مجموعة ترحيلها حتى إن تغيرت قائمة التفعيل.
- حدّث `cmd/worker` لحقن المخطط والمستودعات والمخطط والمقيّم والبوابة، وأصبحت الجاهزية تشترط وجود مخطط التكامل حتى `000005`. أُبقي ترحيل P6 خارج بدء العامل كما كان تصميم الهجرات.
- يدعم `NO_FINANCIAL_IMPACT` حالتي اشتقاق صفر وكون كل المشتقات `NOT_APPLICABLE` بعد حفظ الأدلة، مع صفر إرسال للمحرك.

## أدلة القبول

- [x] حالات `0` و`1` و`N` تمر عبر المسار الجديد دون كسر المسار القديم.
- [x] لا يُرسل أمر للمحرك عند الاشتقاق صفر أو عند كون جميع المشتقات `NOT_APPLICABLE`.
- [x] تعاد استخدام قرارات القواعد المثبتة؛ واختبار `1-to-N` يثبت إنشاء أعضاء أوامر متعددة للمشتق نفسه.
- [x] النتيجة المجهولة للمحرك تُستأنف باستعلام الحالة قبل الإرسال؛ ولا يعاد إرسال العضو المرحّل في replay جزئي مستقل.
- [x] الترحيل الجزئي المستقل يبقي الأب `PARTIALLY_POSTED`، ويستكمل الناجح دون تكراره.
- [x] المجموعة الذرية تعوض العضو المرحّل بعد فشل عضو آخر؛ ويستأنف التعويض المجهول دون تكرار العكس.
- [x] اختبارات PostgreSQL تتحقق من حفظ قرارات القواعد، وحالة كل المشتقات `NOT_APPLICABLE`، وتعدد المجموعات، وحفظ جسم الأمر، وذرية تحديث الأب/المجموعة/الأعضاء/Outbox، ورفض version أو fencing قديم.
- [x] نجحت `go test ./...` مع `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` يشيران إلى PostgreSQL حي؛ شمل التشغيل `tests/e2e` و`tests/integration`.
- [x] نجح `go build ./...` و`git diff --check`.

## الاختبارات ذات الصلة

- `internal/orchestration/ufis_processor_test.go`: `TestUFISProcessorReusesSavedRuleDecisionAndSupportsOneToManyMapping`، `TestUFISProcessorResumesUnknownEngineResultByStatusLookup`، `TestUFISProcessorIndependentPartialReplayDoesNotResubmitPostedMember`، `TestUFISProcessorPersistsAndResumesIndependentPartialPosting`، واختبارات التعويض وعدم الأثر.
- `internal/persistence/postgres/rules_store_integration_test.go`: حفظ وإعادة قراءة تقييم كل طفل، عدم تغيير الدليل، وشرط عدم الأثر عند انطباقه على الجميع.
- `internal/persistence/postgres/posting_set_store_integration_test.go`: ذرية المعاملة، فحص stale version/fencing، تعدد المجموعات وحفظ أعضاء الأوامر.
- `internal/persistence/postgres/derivation_store_integration_test.go`: حفظ قرارات الاشتقاق وإعادة تحميلها بعد تقدم المشتقات.

## الملفات

- `internal/orchestration/ufis_processor.go` و`ufis_store.go`، وتكامل `internal/orchestration/processor.go`.
- `internal/persistence/postgres/orchestration/ufis_posting_store.go` و`rules_store.go` و`derivation_store.go`.
- `migrations/000005_p6_orchestration.up.sql` و`.down.sql`.
- `cmd/worker/main.go` و`internal/config/config.go` و`tests/testsupport/fixture.go`.

أُغلقت `P6-04` بعد تحقق بوابات التنفيذ والاختبارات الحية. سجل اعتماد المرحلة موجود في [الخطة الرئيسية](../archive/plans/ufis_impl_plan.md) و[تقرير إغلاق P6](./P6-completion-report.md).
