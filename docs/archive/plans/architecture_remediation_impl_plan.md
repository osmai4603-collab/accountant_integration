# الخطة التنفيذية — معالجة الفجوات المعمارية (`architecture_remediation`)

> [!NOTE]
> **وثيقة مؤرشفة:** هذه الخطة مكتملة تاريخيًا. لا تُستخدم كمصدر للحالة الحالية؛ المرجع المعتمد هو [المصدر المعتمد لحالة المشروع](../../../CURRENT_PROJECT_STATUS.md)، وخطط التنفيذ اللاحقة تبقى في [docs/plans](../../plans/).

- **نوع الخطة:** `architecture_remediation`
- **الغرض:** معالجة النتائج المعمارية والموثوقية المرصودة في تقرير المراجعة المعمارية المستقلة (`F-01` إلى `F-07`) بصورة تدريجية وآمنة دون إعادة كتابة النظام، مع استيفاء التحقق التكاملي على PostgreSQL.
- **المرجع:** تقرير المراجعة المعمارية المستقلة لمستودع `accountant_integration` (بتاريخ 2026-12-06) + حزمة مهارات `execution_plan_safety` (`.agent/skills/execution_plan_safety/`).
- **تاريخ الإنشاء:** 2026-12-06
- **آخر تحديث:** 2026-12-06

## ملفات الخطة المقسمة

تُقسّم تفاصيل المهام على الملفات التالية داخل `docs/plans/` لتسهيل المراجعة والتنفيذ المتوازي الآمن:

1. **الملف الرئيسي (هذا الملف):** [architecture_remediation_impl_plan.md](architecture_remediation_impl_plan.md) — المراحل، جدول حالة المهام، خريطة الاعتماديات والتوازي، ملكية الملفات، بوابة اعتماد المراحل، وسجل التغييرات.
2. **المرحلة `P1`:** [P1_critical_containment_and_ufis_resilience.md](P1_critical_containment_and_ufis_resilience.md) — احتواء المخاطر العالية في `ordering_key` ومسار `UFISProcessor` (`P1-01`، `P1-02`).
3. **المرحلة `P2`:** [P2_outbox_fencing_and_pipeline_unification.md](P2_outbox_fencing_and_pipeline_unification.md) — تحصين `OutboxStore`، توحيد خط أنابيب التمهيد، ومواءمة توثيق `cmd/migrate` (`P2-01`، `P2-02`، `P2-03`).
4. **المرحلة `P3`:** [P3_config_hardening_and_rate_limit_bounds.md](P3_config_hardening_and_rate_limit_bounds.md) — تشديد تحليل التهيئة، تقييد ذاكرة `RateLimiter`، وبوابة التحقق التكاملي الشامل (`P3-01`، `P3-02`، `P3-03`).

---

## 1. المراحل

| المرحلة | الهدف | المهام | الاعتماديات |
| --- | --- | --- | --- |
| `P1` | إزالة مخاطر الانسداد الدائم لطوابير `ordering_key` ومنع حلقات إعادة المحاولة غير المحدودة في مسار UFIS | `P1-01`، `P1-02` | لا شيء |
| `P2` | حماية `OutboxStore` بـ Fencing، معالجة الرسائل المستنفدة، توحيد التمهيد بين `Processor` و`UFISProcessor`، وتصحيح توثيق `cmd/migrate` | `P2-01`، `P2-02`، `P2-03` | `P1` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P3` | منع التهيئة الصامتة للمدد الزمنية، تقييد ذاكرة `RateLimiter`، واجتياز التحقق التكاملي الكامل على PostgreSQL | `P3-01`، `P3-02`، `P3-03` | `P2` (اكتمال جميع مهامها واعتماد المرحلة) |

---

## 2. حالة المهام

> تُدار الحالة في هذا الجدول فقط وفق قواعد `execute-plan-lifecycle`. الحالات المسموحة: `معلقة`، `قيد التنفيذ`، `محجوبة`، `منفذة`.

| المهمة | المرحلة | الحالة | الاعتماديات | سبب الحجب/الإجراء المطلوب | ملف ARD |
| --- | --- | --- | --- | --- | --- |
| `P1-01` | `P1` | منفذة | لا شيء | — | [ARD-P1-01.md](../../ard/ARD-P1-01.md) |
| `P1-02` | `P1` | منفذة | لا شيء | — | [ARD-P1-02.md](../../ard/ARD-P1-02.md) |
| `P2-01` | `P2` | منفذة | `P1` (اكتمال جميع مهامها واعتماد المرحلة) | — | [ARD-P2-01.md](../../ard/ARD-P2-01.md) |
| `P2-02` | `P2` | منفذة | `P1` (اكتمال جميع مهامها واعتماد المرحلة) | — | [ARD-P2-02.md](../../ard/ARD-P2-02.md) |
| `P2-03` | `P2` | منفذة | `P1` (اكتمال جميع مهامها واعتماد المرحلة) | — | [ARD-P2-03.md](../../ard/ARD-P2-03.md) |
| `P3-01` | `P3` | منفذة | `P2` (اكتمال جميع مهامها واعتماد المرحلة) | — | [ARD-P3-01.md](../../ard/ARD-P3-01.md) |
| `P3-02` | `P3` | منفذة | `P2` (اكتمال جميع مهامها واعتماد المرحلة) | — | [ARD-P3-02.md](../../ard/ARD-P3-02.md) |
| `P3-03` | `P3` | منفذة | `P3-01`، `P3-02` | — | [ARD-P3-03.md](../../ard/ARD-P3-03.md) |

---

## 3. الاعتماديات والتوازي

### 3.1 خريطة الاعتماديات

| المهمة | تعتمد على |
| --- | --- |
| `P1-01` | لا شيء |
| `P1-02` | لا شيء |
| `P2-01` | `P1` (اكتمال `P1-01` و`P1-02` واعتماد المرحلة `P1`) |
| `P2-02` | `P1` (اكتمال `P1-01` و`P1-02` واعتماد المرحلة `P1`) |
| `P2-03` | `P1` (اكتمال `P1-01` و`P1-02` واعتماد المرحلة `P1`) |
| `P3-01` | `P2` (اكتمال `P2-01` و`P2-02` و`P2-03` واعتماد المرحلة `P2`) |
| `P3-02` | `P2` (اكتمال `P2-01` و`P2-02` و`P2-03` واعتماد المرحلة `P2`) |
| `P3-03` | `P3-01`، `P3-02` |

### 3.2 مجموعات التنفيذ المتوازي المرشحة

| المجموعة | المهام | اعتمادياتها | التداخل والقيود | حالة السماح بالتوازي |
| --- | --- | --- | --- | --- |
| `A` (`P1`) | `P1-01`، `P1-02` | لا توجد علاقة اعتماد بينهما | `P1-01` تعدّل `internal/persistence/postgres/ingestion/lifecycle_store.go`، بينما `P1-02` تعدّل `internal/orchestration/` و`cmd/worker/bootstrap.go`. لا يوجد تداخل ملفات، لكن يشترط تشغيل اختبارات تكامل `P1` بعد الدمج. | مسموح بالتوازي مع الالتزام بجدول الملكية وإجراء `execution-safety` |
| `B` (`P2`) | `P2-01`، `P2-02`، `P2-03` | تبدأ فقط بعد اعتماد `P1` | `P2-01` تعدّل `migrations/` و`outbox_store.go` و`internal/reliability/outbox.go`؛ `P2-02` تعدّل `internal/orchestration/`؛ `P2-03` تعدّل `README.md`. لا تداخل في الملفات. | مسموح بالتوازي بعد اعتماد `P1` وموافقة المستخدم على هجرة `P2-01` |
| `C` (`P3`) | `P3-01`، `P3-02` | تبدأ فقط بعد اعتماد `P2` | `P3-01` تعدّل `internal/config/`؛ `P3-02` تعدّل `internal/server/rate_limit*`. لا تداخل في الملفات. | مسموح بالتوازي بعد اعتماد `P2`؛ يليها `P3-03` تتابعياً |

### 3.3 ملكية الملفات والتنسيق والدمج

| المهمة | الملفات/الحزم التي تملك حق تعديلها | الملفات المشتركة المحظور تعديلها دون تنسيق | مسؤول التنسيق/الدمج |
| --- | --- | --- | --- |
| `P1-01` | `internal/persistence/postgres/ingestion/lifecycle_store.go`، وملفات اختبارها في `internal/persistence/postgres/` أو `tests/integration/` | `internal/contracts/lifecycle_fsm.go`، `internal/orchestration/*` | منسق التنفيذ (Coordinator) |
| `P1-02` | `internal/orchestration/ufis_processor.go`، `internal/orchestration/ufis_posting.go`، `internal/orchestration/ufis_processor_test.go`، `cmd/worker/bootstrap.go` | `internal/persistence/postgres/*`، `internal/orchestration/processor.go` | منسق التنفيذ (Coordinator) |
| `P2-01` | `migrations/000014_*`، `internal/persistence/postgres/ingestion/outbox_store.go`، `internal/persistence/postgres/health.go` (إن لزم)، `internal/reliability/outbox.go`، `internal/reliability/outbox_test.go` | `internal/orchestration/*`، `README.md` | منسق التنفيذ (Coordinator) |
| `P2-02` | `internal/orchestration/processor.go`، `internal/orchestration/ufis_processor.go`، `internal/orchestration/prepare.go` (جديد)، `internal/orchestration/processor_test.go` | `internal/persistence/postgres/*`، `cmd/worker/bootstrap.go` | منسق التنفيذ (Coordinator) |
| `P2-03` | `README.md` | كل ملفات Go و`migrations/` | منسق التنفيذ (Coordinator) |
| `P3-01` | `internal/config/config.go`، `internal/config/config_test.go` | `internal/server/*`، `deploy/*` | منسق التنفيذ (Coordinator) |
| `P3-02` | `internal/server/rate_limit.go`، `internal/server/rate_limit_test.go` | `internal/config/*`، `cmd/api/*`، `cmd/admin/*` | منسق التنفيذ (Coordinator) |
| `P3-03` | لا تعدّل كوداً إنتاجياً (تشغيل فحوصات وبوابات تحقق وتوثيق النتائج) | جميع ملفات الكود والهجرات | منسق التنفيذ (Coordinator) |

---

## 4. اعتماد المراحل وإدارة التغييرات

### 4.1 معايير اعتماد المرحلة

| المرحلة | معايير الاعتماد الإلزامية | الدليل المطلوب |
| --- | --- | --- |
| `P1` | إغلاق `P1-01` و`P1-02` وتقارير `ARD-P1-01.md` و`ARD-P1-02.md`؛ مراجعة مستقلة (أو مراجعة ذاتية مصرح بها عند التعذر) لكلا التغييرين؛ نجاح `go vet ./...` و`go test -race -count=1 ./...` واختبار تكامل `ClaimNext` على PostgreSQL | تقارير ARD + سجلات الأوامر ونتائج الاختبار + تقرير المراجعة |
| `P2` | إغلاق `P2-01` و`P2-02` و`P2-03` وتقارير ARD المقابلة؛ مراجعة مستقلة لهجرة `000014` وتعديل `OutboxStore`؛ نجاح تطبيق الهجرة `up` و`down` واختبارات التنافس والانحدار؛ تحقق `scripts/check_docs_links.py` | تقارير ARD + مخرجات `cmd/migrate` و`go test -race` + تقرير المراجعة |
| `P3` | إغلاق `P3-01` و`P3-02` و`P3-03`؛ نجاح `go vet ./...` و`go test -race -count=1 ./...` مع `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` دون أخطاء؛ جاهزية ملفات النشر | تقارير ARD + سجل الاختبارات الشاملة + سجل التحقق النهائي |

### 4.2 سجل اعتماد المراحل

| المرحلة | الحالة | تاريخ التحقق | الأدلة والنتائج | النواقص/المخاطر |
| --- | --- | --- | --- | --- |
| `P1` | معتمدة | 2026-12-06 | أُغلقت `P1-01` و`P1-02` بأدلتهما في `ARD-P1-01.md` و`ARD-P1-02.md`؛ نجح `go vet ./...` و`go test -race -count=1 ./...`؛ اجتاز اختباري `ClaimNext` الخاصان بـ `NO_FINANCIAL_IMPACT` و`TERMINAL_FAILED` PostgreSQL 16 فعليًا في بيئة معزولة | لا توجد نواقص ضمن بوابة P1 |
| `P2` | معتمدة | 2026-12-06 | اكتملت مهام P2 واعتمدت الخطة التفصيلية بعد الفحوصات والمراجعة | لا توجد نواقص ضمن بوابة P2 |
| `P3` | معتمدة | 2026-12-06 | نجح `go vet ./...`؛ نجح `go test -race -p 1 -count=1 ./...` على PostgreSQL 16 فعلي؛ نجح `make docker-build` و`make docker-smoke` | لا توجد نواقص ضمن بوابة P3 |

### 4.3 سجل تغييرات الخطة

| المعرّف | التاريخ | التغيير وسببه | الأثر على النطاق/الاعتماديات/التوازي/المخاطر | الموافقة | الحالة |
| --- | --- | --- | --- | --- | --- |
| `CHG-001` | 2026-12-06 | إنشاء خطة `architecture_remediation` بناءً على تقرير المراجعة المعمارية المستقلة | تحديد 3 مراحل و8 مهام ومعايير قبولها | بانتظار موافقة المستخدم على القرارات المفتوحة قبل تنفيذ `P1-01` و`P2-01` | مقترح |
| `CHG-002` | 2026-12-06 | اعتماد سلوك `ordering_key` في `P1-01`: استثناء `NO_FINANCIAL_IMPACT` فقط مع إبقاء الحجب عند `TERMINAL_FAILED` و`ENGINE_REJECTED` | يحدد شرط `prior.status NOT IN ('POSTED', 'REJECTED', 'NO_FINANCIAL_IMPACT')` في `P1-01` | موافق عليه من المستخدم | معتمد |

---

## 5. القرارات المطلوبة والمخاطر الرئيسية قبل البدء

1. **قرار سلوك `ordering_key` عند الفشل النهائي (`P1-01`) — محسوم:** تم اعتماد استثناء `NO_FINANCIAL_IMPACT` فقط، وإبقاء الحجب عند `TERMINAL_FAILED` و`ENGINE_REJECTED` لضمان الترتيب المالي الصارم حتى المعالجة أو الـ `replay` (`CHG-002`).
2. **موافقة تعديل المخطط والسلوك (`P2-01`):** إضافة حالة نهائية (`FAILED` أو `DEAD_LETTER`) إلى `outbox_messages` عبر هجرة `000014` يمس مخطط قاعدة البيانات وسلوك التسليم، ويتطلب موافقة صريحة قبل التنفيذ وفق قاعدة `execute-plan-lifecycle`.
3. **توفر قاعدة بيانات PostgreSQL للتحقق:** اعتماد `P1` و`P2` و`P3` يتطلب تشغيل اختبارات التكامل على PostgreSQL فعلي (`INTEGRATION_DB_DSN` و`ENGINE_DB_DSN`).
