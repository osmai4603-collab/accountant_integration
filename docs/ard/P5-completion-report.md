# تقرير إتمام المرحلة `P5` — التأسيس المرجعي والمستودعات المعرفية

- **المرحلة:** `P5`
- **العنوان:** التأسيس المرجعي وحسم القرارات والمستودعات المعرفية
- **تاريخ الإتمام:** 2026-12-03
- **الحالة:** معتمدة
- **الخطة:** [P5-ufis-foundations-and-dictionaries.md](../archive/plans/P5-ufis-foundations-and-dictionaries.md)
- **الخطة الرئيسية:** [ufis_impl_plan.md](../archive/plans/ufis_impl_plan.md)
- **المرحلة السابقة:** `P4` معتمدة بتاريخ 2026-12-02.

---

## 1. هدف المرحلة والنتيجة

تحقق هدف `P5` بالكامل:

- حُسمت القرارات المعمارية `ADQ-01`..`ADQ-07` بموافقة المستخدم الصريحة.
- أُنتج البحث المرجعي التكميلي للمعايير الأربعة.
- أُصدرت مواصفة ملزمة للمستودعات المعرفية الأربعة وحدودها ونموذج إصداراتها.
- وُسّعت عقود `internal/contracts` لدعم `0 / 1 / N` دون كسر `P1/P2`.
- أُنشئت هجرة `000004` لجداول UFIS وقرارات الاشتقاق والأحداث المشتقة، مع مطابقة `FSM` و`CHECK` والحارس.
- نُفذت اختبارات الوحدة والتكامل، وتحققت دورة `up → down → up`.

---

## 2. المهام وتقارير ARD

| المهمة | الوصف | الحالة | التقرير |
| :--- | :--- | :---: | :--- |
| `P5-01` | البحث المرجعي وحسم `ADQ` | منفذة | [ARD-P5-01](./ARD-P5-01.md) |
| `P5-02` | مواصفة المستودعات الأربعة | منفذة | [ARD-P5-02](./ARD-P5-02.md) |
| `P5-03` | عقود `DerivedFinancialEvent` و`FSM` | منفذة | [ARD-P5-03](./ARD-P5-03.md) |
| `P5-04` | هجرات UFIS و`derived_financial_events` | منفذة | [ARD-P5-04](./ARD-P5-04.md) |

---

## 3. القرارات المعتمدة

| القرار | الاختيار |
| :--- | :--- |
| `ADQ-01` | **(ج) هجين** — التكامل يقرر `0/1/N`، والمحرك يتحقق ويرحّل. |
| `ADQ-02` | **(أ)** — حدث أب في `inbox_events` + مشتقات بمفتاح دلالي. |
| `ADQ-03` | **(أ) هجين** — `Events/Data` عقود مؤرخة، `Rules/Mapping` سجلات DB. |
| `ADQ-04` | **(أ)** — `1-to-1` مسار توافق افتراضي. |
| `ADQ-05` | **(أ)** — مواءمة دلالية للمعايير الأربعة. |
| `ADQ-06` | **(أ)** — `JournalDraft` عقد الإرسال الوحيد. |
| `ADQ-07` | **(ج) هجين** — ذرية للمترابط، ترحيل جزئي مضبوط للمستقل. |

التفاصيل والمبررات في [UFIS_STANDARDS_COMPLEMENT_AR.md](../analysis/UFIS_STANDARDS_COMPLEMENT_AR.md) و[UFIS_DICTIONARIES_SPEC_AR.md](../architecture/UFIS_DICTIONARIES_SPEC_AR.md).

---

## 4. المخرجات الرئيسية

### 4.1 التوثيق

- `docs/analysis/UFIS_STANDARDS_COMPLEMENT_AR.md` — `ISO 20022`, `IFRS`, `XBRL`, `SBVR`.
- `docs/architecture/UFIS_DICTIONARIES_SPEC_AR.md` — المواصفة الملزمة للمستودعات الأربعة.
- تحديث [ufis_impl_plan.md](../archive/plans/ufis_impl_plan.md): جدول `ADQ`، حالات المهام، سجل اعتماد المرحلة، وسجل التغييرات.

### 4.2 العقود

- `internal/contracts/derived_event.go`:
  - `DerivedFinancialEvent`, `DerivationDecision`, `DerivationOutcome`, `DerivedEventStatus`.
  - `ComputeSubIdempotencyKey` بصيغة مؤرخة `ufis-sub-idempotency-v1`.
  - `ErrDerivationIdentityCollision` و`ErrInvalidDerivationDecision` وغيرها.
- `internal/contracts/envelope.go`: `NO_FINANCIAL_IMPACT`, `PARTIALLY_POSTED`.
- `internal/contracts/lifecycle_fsm.go`: انتقالات `ADQ-07` الجديدة.

### 4.3 قاعدة البيانات

- `migrations/000004_ufis_foundations_and_dictionaries.up.sql`.
- `migrations/000004_ufis_foundations_and_dictionaries.down.sql`.
- الجداول: `ufis_knowledge_releases`, `ufis_financial_events_catalog`, `ufis_financial_rules`, `ufis_accounting_mappings`, `derivation_decisions`, `derived_financial_events`.
- triggers: دليل `NO_FINANCIAL_IMPACT`، منع تداخل النوافذ، وحارس الحالات المحدّث.

---

## 5. أدلة التحقق

| الفحص | الأمر | النتيجة |
| :--- | :--- | :--- |
| عقود الوحدة | `go test ./internal/contracts/... -count=1` | `ok` |
| اختبارات الحزمة كاملة | `go test ./... -count=1` | نجحت كل الحزم |
| تكامل PostgreSQL | `INTEGRATION_DB_DSN=... go test ./internal/persistence/postgres/... -count=1 -v` | نجحت اختبارات P5 الأربعة واختبارات P2/P4 |
| دورة الهجرة | `psql` على PostgreSQL 18.6: `up → down → up` | نجحت دون أخطاء |
| قيود الدلالة | اختبارات `NO_FINANCIAL_IMPACT`، التصادم، النوافذ، شكل القرار | كل الحالات المتوقعة مرفوضة/مقبولة بشكل صحيح |
| البناء | `go build ./...` | نجح |
| نظافة الفروقات | `git diff --check` | لا أخطاء مسافات |

**ملاحظة:** اختبارات `internal/persistence/postgres` التي تحتاج قاعدة بيانات تُتخطى تلقائياً عند غياب `INTEGRATION_DB_DSN`؛ وقد شُغّلت فعلياً بقاعدة PostgreSQL محلية أثناء إغلاق المرحلة.

---

## 6. حالة المستودع عند الإغلاق

- **الفرع:** `main`.
- **الـ Commit:** لم يُنشأ commit ضمن طلب التنفيذ؛ التغييرات موجودة في شجرة العمل.
- **الملفات المعدّلة (10):**
  - `README.md`
  - `cmd/api/p2_e2e_integration_test.go`
  - `docs/archive/plans/P5-ufis-foundations-and-dictionaries.md`
  - `docs/archive/plans/ufis_impl_plan.md`
  - `internal/contracts/envelope.go`
  - `internal/contracts/lifecycle_fsm.go`
  - `internal/contracts/lifecycle_fsm_test.go`
  - `internal/persistence/postgres/health.go`
  - `internal/persistence/postgres/p2_postgres_integration_test.go`
  - `internal/persistence/postgres/p4_migration_test.go`
- **الملفات الجديدة (12):**
  - `docs/analysis/UFIS_STANDARDS_COMPLEMENT_AR.md`
  - `docs/architecture/UFIS_DICTIONARIES_SPEC_AR.md`
  - `docs/ard/ARD-P5-01.md` … `ARD-P5-04.md`
  - `docs/ard/P5-completion-report.md`
  - `internal/contracts/derived_event.go`
  - `internal/contracts/derived_event_test.go`
  - `internal/persistence/postgres/ufis_schema_test.go`
  - `migrations/000004_ufis_foundations_and_dictionaries.up.sql`
  - `migrations/000004_ufis_foundations_and_dictionaries.down.sql`
- **التغييرات غير المرتبطة:** لا توجد؛ اقتصرت التعديلات على نطاق `P5`.
- **الأسرار:** لم تُدرج أي أسرار أو مفاتيح أو بيانات اعتماد.

---

## 7. المهام القابلة للتنفيذ بالتوازي

بعد اعتماد `P5`:

| المجموعة | المهام | الحالة | ملاحظات |
| :---: | :--- | :---: | :--- |
| **U-A** | `P6-01`، `P6-02` | **جاهزة للتوازي الكامل** | `P6-01` يملك `internal/derivation/*`، و`P6-02` يملك `internal/rules/*`؛ كلاهما يقرأ `internal/contracts` دون تعديله. |
| **متسلسلة** | `P6-03` ثم `P6-04` | محجوبة | تبدأ بعد اكتمال `P6-01` و`P6-02`. |
| **U-B** | `P7-01`، `P7-02` | محجوبة | تبدأ بعد اعتماد `P6`. |
| **متسلسلة** | `P8-01` ثم `P8-02` | محجوبة | تبدأ بعد اعتماد `P7`. |

---

## 8. المخاطر المتبقية والانتقال إلى `P6`

| الخطر | الأثر | التخفيف |
| :--- | :--- | :--- |
| كتابة موازية على الجداول المؤرخة | تداخل نوافذ رغم الـtrigger | استخدام `cmd/admin` في `P7` مع القفل الاستشاري القائم |
| إساءة استخدام `DerivedSeq` كهوية | تكرار أو فقدان مشتقات | التحقق في Go + فرادة DB على المفتاح الدلالي |
| قرار `NO_FINANCIAL_IMPACT` بلا دليل | أثر محاسبي غير مبرر | trigger + تحقق العقد + اختبارات |
| تعارض `JournalDraft` مع تعدد المشتقات | فشل الترحيل | `ADQ-06` يثبت العقد الواحد، ومجموعة الترحيل تدير التعدد |
| عدم تطابق `FSM` مع SQL مستقبلاً | رفض/قبول خاطئ للحالات | اختبارات `P5-04` ومزامنة موثقة بين الملفين |

**بوابة `P6`:** مفتوحة. يمكن البدء بـ`P6-01` و`P6-02` بالتوازي، على ألا يُعدّل أي منهما `internal/contracts/*` دون `CHG` منسق.

---

## 9. إقرار الاعتماد

أُغلقت المرحلة `P5` بعد استيفاء معايير القبول وإنشاء تقارير `ARD-P5-01..04`، وتحديث حالة المهام وسجل اعتماد المراحل في [ufis_impl_plan.md](../archive/plans/ufis_impl_plan.md). المراجعة ذاتية وموثقة؛ لا أدعي مراجعة مستقلة من منفذ آخر.
