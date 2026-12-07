# الخطة التنفيذية — معالجة الملاحظات المعمارية (`architecture_remediation_v2`)

> [!NOTE]
> **وثيقة مؤرشفة:** اكتملت مهام الخطة واعتمدت مراحلها. لا تُستخدم كمصدر للحالة الحالية؛ راجع [حالة المشروع المعتمدة](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **نوع الخطة:** `architecture_remediation_v2`
- **الغرض:** معالجة المخاطر المعمارية، وانتهاكات حدود المسؤوليات، والاقتران التشغيلي، وضعف الترابط المرصودة في تقرير المراجعة المعمارية المستقلة مع الالتزام التام ببوابات سلامة التنفيذ.
- **المرجع:** [ARCHITECTURE_AUDIT_REPORT_2026-12-08_AR.md](../analysis_reports/ARCHITECTURE_AUDIT_REPORT_2026-12-08_AR.md) (المراجعة `ad1eabf`، بتاريخ `2026-12-08`)
- **معيار الحوكمة:** مهارة `execute-plan-lifecycle` (`v2.0.0`) + مهارة `execution-safety` (`v2.0.0`) + عقد التسليم (`handoff_schema_version: 1.0`)
- **تاريخ الإنشاء:** 2026-12-08
- **آخر تحديث:** 2026-12-08

> **هيكل تقسيم الخطة:**  
> حُفظت الخطة الرئيسية وملفات مراحلها معاً في [مجلد أرشيف الخطط](.) بعد اكتمال التنفيذ:
>
> - [P1 — فك الاقتران التشغيلي وتحسين المسار الحرج لـ UFIS](architecture_remediation_v2/P1_operational_decoupling_and_ufis_hotpath.md)
> - [P2 — فصل حدود الطبقات وتحصين Outbox وتنظيف التخزين](architecture_remediation_v2/P2_boundary_refactoring_and_outbox_fencing.md)
> - [P3 — توحيد التنسيق وفحص الأداء وتحديث اللياقة والتوثيق](architecture_remediation_v2/P3_orchestration_unification_and_verification.md)
> - [دليل بوابات السلامة (`G0`–`G8`) وعقد التسليم](architecture_remediation_v2/EXECUTION_SAFETY_GATES_AND_HANDOFF.md)

---

## 1. المراحل

| المرحلة | الهدف | المهام | الاعتماديات |
| --- | --- | --- | --- |
| `P1` | فك الاقتران التشغيلي بين `cmd/admin` و`cmd/worker` وإزالة النداء المزدوج للمحرك في مسار `UFIS` الطبيعي (`ARCH-001`, `ARCH-003`) | `P1-01`، `P1-02` | لا شيء |
| `P2` | فصل منافذ التخزين عن طبقة النقل في `internal/admin`، وإضافة `fencing_token` لـ `outbox_messages`، وإزالة الاستنتاج الضمني في `LifecycleStore` (`ARCH-002`, `ARCH-004`, `ARCH-005`, `ARCH-006`) | `P2-01`، `P2-02`، `P2-03` | `P1` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P3` | توحيد/عزل مسار `P2` و`UFIS` في `internal/orchestration`، والتحقق من أداء فهرسة القافلة، وتحديث اختبارات اللياقة والتوثيق (`ARCH-003`, `ARCH-007`, `ARCH-008`) | `P3-01`، `P3-02` | `P2` (اكتمال جميع مهامها واعتماد المرحلة) |

---

## 2. حالة المهام

| المهمة | المرحلة | الحالة | الاعتماديات | سبب الحجب/الإجراء المطلوب | ملف ARD |
| --- | --- | --- | --- | --- | --- |
| `P1-01` | `P1` | منفذة ومتحققة | لا شيء | أزيلت جاهزية المحرك من startup/readiness، وواجهات Worker وReplay محمية وفق الخطة | [ARD-P1-remediation-v2-01.md](../../ard/ARD-P1-remediation-v2-01.md) |
| `P1-02` | `P1` | منفذة ومتحققة | لا شيء | المسار الجديد PENDING يتجاوز GetStatus ويحتفظ بمسار الاستئناف | [ARD-P1-remediation-v2-02.md](../../ard/ARD-P1-remediation-v2-02.md) |
| `P2-01` | `P2` | منفذة ومتحققة | `P1` (اكتمال جميع مهامها واعتماد المرحلة) | منفذ ومتحقق ضمن اعتماد P2 | [ARD-P2-remediation-v2.md](../../ard/ARD-P2-remediation-v2.md) |
| `P2-02` | `P2` | منفذة ومتحققة | `P1` (اكتمال جميع مهامها واعتماد المرحلة) | منفذ ومتحقق ضمن اعتماد P2 | [ARD-P2-remediation-v2.md](../../ard/ARD-P2-remediation-v2.md) |
| `P2-03` | `P2` | منفذة ومتحققة | `P1` (اكتمال جميع مهامها واعتماد المرحلة) | منفذ ومتحقق ضمن اعتماد P2 | [ARD-P2-remediation-v2.md](../../ard/ARD-P2-remediation-v2.md) |
| `P3-01` | `P3` | منفذة ومتحققة | `P2` (اكتمال جميع مهامها واعتماد المرحلة) | تم توحيد Submit/status lookup وإضافة تعليق الإيقاف التدريجي لمسار P2 | [ARD-P3-remediation-v2-01.md](../../ard/ARD-P3-remediation-v2-01.md) |
| `P3-02` | `P3` | منفذة ومتحققة؛ الأداء PostgreSQL مسجل NOT_RUN حسب الخطة | `P2` (اكتمال جميع مهامها واعتماد المرحلة)، `P3-01` | أضيفت قاعدة os.Getenv/os.LookupEnv؛ لم تتوفر DSNs لـ EXPLAIN، فسُجلت النتيجة NOT_RUN صراحةً | [ARD-P3-remediation-v2-02.md](../../ard/ARD-P3-remediation-v2-02.md) |

---

## 3. تفاصيل المهام

### المرحلة `P1` — فك الاقتران التشغيلي وتحسين المسار الحرج لـ UFIS

> التفاصيل الكاملة والأمثلة التنفيذية في: [P1_operational_decoupling_and_ufis_hotpath.md](architecture_remediation_v2/P1_operational_decoupling_and_ufis_hotpath.md)

#### `P1-01` — فك اقتران جاهزية وإقلاع `cmd/admin` عن `cmd/worker` (`ARCH-001`)

- **المشكلة التي تحلها:** فشل بدء تشغيل `cmd/admin` وتعطل `/readyz` بالكامل عند توقف `cmd/worker` أو دخوله في `Drain`، إضافة إلى تجاهل `cmd/worker` لفشل ربط `WORKER_HEALTH_ADDR` بتحذير صامت.
- **الهدف الذي تحققه:** استقلالية إقلاع وجاهزية `cmd/admin` لجميع عمليات التحكم والقراءة والمطابقة أثناء غياب `worker`، مع إرجاع `503` محصوراً بمسار `Replay` فقط عند تعذر الوصول لـ `worker`، وجعل فشل ربط `WORKER_HEALTH_ADDR` قاتلاً عند تفعيل `ENGINE_STATUS_AUTH_TOKEN`.
- **نطاق المهمة:** يشمل `cmd/admin/main.go`، `cmd/worker/main.go`، `internal/admin/` (معالجة خطأ عدم توفر `Replay` فقط)، واختباراتها. لا يشمل تغيير بروتوكول `statushttp`/`statusclient` ولا تغيير `NetworkPolicy`.
- **خطوات التنفيذ:**
  1. إزالة `engineStatus.Ping(startupCtx)` من فحص الإقلاع الإلزامي في `cmd/admin/main.go` ومن `readinessCheck` (`/readyz`).
  2. تعديل `cmd/worker/main.go` ليرجع خطأً ويُنهي التشغيل إذا تعذر ربط `WORKER_HEALTH_ADDR` بينما `cfg.EngineStatusToken != ""`.
  3. التأكد من أن `POST /admin/v1/events/{id}/replay` يعيد `503 Service Unavailable` مع رسالة واضحة عند تعذر الوصول إلى خدمة حالة المحرك في `worker`.
  4. إضافة اختبار تكامل/وحدة يثبت نجاح إقلاع و`/readyz` في `cmd/admin` وخدمة `GET /admin/v1/events` عند توقف `worker`.
- **الاعتماديات:** لا شيء.
- **معايير القبول:**
  - [ ] يقلع `cmd/admin` ويجتاز `/readyz` عندما يكون `worker` متوقفاً.
  - [ ] ينفذ `GET /admin/v1/events` بنجاح أثناء توقف `worker`، ويعيد `Replay` حالة `503` فقط.
  - [ ] ينهي `cmd/worker` التشغيل بخطأ إذا فشل ربط `WORKER_HEALTH_ADDR` مع ضبط `ENGINE_STATUS_AUTH_TOKEN`.
  - [ ] نجاح `go test -race -count=1 ./cmd/admin ./cmd/worker ./internal/admin`.
- **ملاحظة التوازي:** متوازية مع `P1-02` (ملكية منفصلة تماماً؛ لا تداخل في الحزم أو الملفات).

#### `P1-02` — إلغاء استدعاء `GetStatus` المزدوج في المسار الطبيعي لـ `UFIS` (`ARCH-003`)

- **المشكلة التي تحلها:** في `internal/orchestration/ufis_posting.go:16-41`، يُحوَّل العضو من `PENDING` إلى `SUBMITTED` ثم يدخل مباشرة في شرط `if member.Status == "SUBMITTED"` ويستدعي `engine.GetStatus` قبل `engine.Submit` في كل ترحيل جديد.
- **الهدف الذي تحققه:** تقليص نداءات المحرك في المسار الطبيعي لـ UFIS (`PENDING -> POSTED`) إلى نداء `Submit` واحد فقط، مع الحفاظ الكامل على `GetStatus` في مسار الاستئناف (`Crash Recovery`) عندما يكون العضو محفوظاً مسبقاً بحالة `SUBMITTED` أو `RECONCILIATION_REQUIRED`.
- **نطاق المهمة:** يشمل `internal/orchestration/ufis_posting.go` و`internal/orchestration/ufis_processor_test.go`. لا يشمل تغيير بنية `UFISProcessor` أو دمج مسار `P2`.
- **خطوات التنفيذ:**
  1. تسجيل الحالة الابتدائية للعضو قبل التحديث (`wasPending := member.Status == "PENDING"`) في `processMember`.
  2. تخطي كتلة `GetStatus` عندما تكون `wasPending == true` والانتقال مباشرة إلى كتلة `Submit`.
  3. إضافة اختبارات وحدة تتحقق من عدد استدعاءات `GetStatus` (`0` في المسار الجديد، و`1` في مسار الاستئناف من `SUBMITTED`).
- **الاعتماديات:** لا شيء.
- **معايير القبول:**
  - [ ] عدد استدعاءات `GetStatus` يساوي `0` عند معالجة عضو جديد بحالة `PENDING`.
  - [ ] عدد استدعاءات `GetStatus` يساوي `1` عند استئناف عضو محفوظ بحالة `SUBMITTED` أو `RECONCILIATION_REQUIRED`.
  - [ ] نجاح `go test -race -count=1 ./internal/orchestration ./tests/contract`.
- **ملاحظة التوازي:** متوازية مع `P1-01` (ملكية منفصلة تماماً).

---

### المرحلة `P2` — فصل حدود الطبقات وتحصين Outbox وتنظيف التخزين

> التفاصيل الكاملة في: [P2_boundary_refactoring_and_outbox_fencing.md](architecture_remediation_v2/P2_boundary_refactoring_and_outbox_fencing.md)

#### `P2-01` — استخراج منافذ وعقود `internal/admin/port` (`ARCH-002`)

- **المشكلة التي تحلها:** جمع `internal/admin` بين طبقة النقل HTTP ومنطق التطبيق وتعريفات منافذ التخزين، مما يجبر `internal/persistence/postgres/admin` و`ufis` على استيراد حزمة النقل.
- **الهدف الذي تحققه:** عكس اتجاه الاعتماد بحيث تستورد كل من `internal/admin` و`internal/persistence/postgres/*` حزمة منافذ نقية خالية من `net/http` (`internal/admin/port`)، مع فرض ذلك آلياً في اختبارات الحدود.
- **نطاق المهمة:** يشمل `internal/admin/ufis.go`, `internal/admin/types_events.go`, `internal/admin/handler.go`, `internal/admin/service*.go`, `internal/persistence/postgres/admin/*`, `internal/persistence/postgres/ufis/*`, و`tests/contract/architecture_boundaries_test.go`. لا يشمل تغيير مسارات أو عقود `openapi-admin.yaml`.
- **خطوات التنفيذ:**
  1. إنشاء حزمة `internal/admin/port` خالية تماماً من `net/http` لنقل واجهات `EventStore`, `UFISAdminStore`, `ConnectorAdminStore`, `ConvoyUnblocker` والـ DTOs المشتركة (`EventSummary`, `EventQuery`, `EventPage`, `UFISVersion`, إلخ).
  2. تحديث `internal/admin` لاستخدام `internal/admin/port` (أو alias عند الحاجة للحفاظ على التوافق الداخلي).
  3. تحديث `internal/persistence/postgres/admin` و`internal/persistence/postgres/ufis` لاستيراد `internal/admin/port` بدلاً من `internal/admin`.
  4. إضافة قاعدة في `tests/contract/architecture_boundaries_test.go` تحظر استيراد أي حزمة تحت `internal/persistence/postgres/*` لحزم النقل (`internal/admin`).
- **الاعتماديات:** `P1` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [ ] خلو `internal/admin/port` من أي استيراد لحزمة `net/http`.
  - [ ] خلو `internal/persistence/postgres/*` من أي استيراد لحزمة `internal/admin`.
  - [ ] نجاح `go test -race -count=1 ./...` واجتياز القاعدة الجديدة في `tests/contract`.
- **ملاحظة التوازي:** متوازية مع `P2-02`، لكنها تتقاطع دلالياً مع `P2-03` في `tests/contract` لذا يفضّل دمجها قبل تحديث قواعد الاختبار المشتركة أو تنسيق `architecture_boundaries_test.go` عبر مالك واحد.

#### `P2-02` — إضافة `fencing_token` رقمي لجدول `outbox_messages` (`ARCH-004`)

- **المشكلة التي تحلها:** اعتماد `OutboxStore.MarkDelivered`, `MarkRetry`, `MarkDeadLetter` على مطابقة `lease_owner` النصي، مما قد يسمح بتضارب تحديث الحالة إذا أعاد نفس العامل سحب الرسالة بعد انتهاء الـ lease.
- **الهدف الذي تحققه:** فرض مبارزة رقمية (`fencing_token`) متزايدة في جدول `outbox_messages` وتمريرها عبر `reliability.OutboxMessage` إلى عمليات التحديث.
- **نطاق المهمة:** يشمل إنشاء هجرة `migrations/000017_outbox_fencing_token.{up,down}.sql`، تحديث `internal/reliability/outbox.go`، وتحديث `internal/persistence/postgres/ingestion/outbox_store.go`. لا يشمل تغيير `inbox_events`.
- **خطوات التنفيذ:**
  1. إنشاء زوج الهجرة `000017` لإضافة `fencing_token BIGINT NOT NULL DEFAULT 0` على `outbox_messages`.
  2. إضافة حقل `FencingToken int64` إلى `reliability.OutboxMessage` وتمريره في `OutboxStore` (`MarkDelivered`, `MarkRetry`, `MarkDeadLetter`).
  3. تحديث استعلام `ClaimNext` في `OutboxStore` لزيادة `fencing_token = fencing_token + 1` وإعادته، والتحقق من `AND fencing_token=$...` في كل تحديث.
  4. إضافة اختبار وحدة/تكامل يثبت رفض التحديث بالرمز القديم حتى مع تطابق `workerID`.
- **الاعتماديات:** `P1` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [ ] توفر زوج هجرة `000017` قابلة للتطبيق والتراجع بأمان (`up`/`down`).
  - [ ] فشل `MarkDelivered`/`MarkRetry` عند تمرير `fencing_token` قديم.
  - [ ] نجاح `go test -race -count=1 ./internal/reliability ./internal/persistence/postgres/...`.
- **ملاحظة التوازي:** متوازية مع `P2-01`، لكن يجب عدم تعديل `outbox_store.go` أو `migrations/` من أي مهمة أخرى.

#### `P2-03` — إزالة استنتاج الآثار الجانبية في `LifecycleStore` وتوحيد `WORKER_ACTOR_ID` (`ARCH-005`, `ARCH-006`)

- **المشكلة التي تحلها:** استمرار `LifecycleStore.Transition` في استنتاج `recordAttempt` و`recordSubmission` من حالة `To`/`From`/`EngineResult`، وقراءة `WORKER_ACTOR_ID` مباشرة via `os.Getenv` في `cmd/worker/bootstrap.go`.
- **الهدف الذي تحققه:** حصر قرار الآثار الجانبية بالأعلام الصريحة في `orchestration.EventTransition` فقط، ومركزة قراءة `WORKER_ACTOR_ID` داخل `internal/config/config.go`.
- **نطاق المهمة:** يشمل `internal/persistence/postgres/ingestion/lifecycle_store.go`، `internal/orchestration/processor.go`، `internal/config/config.go`، و`cmd/worker/bootstrap.go`.
- **خطوات التنفيذ:**
  1. مراجعة جميع مستدعي `LifecycleStore.Transition` للتأكد من ضبط `RecordAttempt` و`RecordSubmission` (إضافة حقل `RecordSubmission bool` إذا لزم الأمر) صراحةً.
  2. إزالة الشروط الضمنية (`|| transition.To == ...`) من `LifecycleStore.Transition`.
  3. إضافة `WorkerActorID string` إلى `config.Config` في `internal/config/config.go` واستخدام `cfg.WorkerActorID` في `cmd/worker/bootstrap.go`.
- **الاعتماديات:** `P1` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [ ] خلو `LifecycleStore.Transition` من استنتاج الآثار الجانبية بناءً على `From`/`To`/`EngineResult`.
  - [ ] خلو `cmd/worker/bootstrap.go` من `os.Getenv`.
  - [ ] نجاح `go test -race -count=1 ./internal/config ./internal/orchestration ./internal/persistence/postgres/... ./cmd/worker`.
- **ملاحظة التوازي:** لا تتقاطع في الملفات مع `P2-01` أو `P2-02` (تُعدّل `lifecycle_store.go` بينما تعدّل `P2-02` `outbox_store.go`).

---

### المرحلة `P3` — توحيد التنسيق وفحص الأداء وتحديث اللياقة والتوثيق

> التفاصيل الكاملة في: [P3_orchestration_unification_and_verification.md](architecture_remediation_v2/P3_orchestration_unification_and_verification.md)

#### `P3-01` — تقليص اقتران `internal/orchestration` وتوحيد بوابة الإرسال للمحرك (`ARCH-003`)

- **المشكلة التي تحلها:** ارتفاع `Ce=11` في `internal/orchestration` ووجود دالتين متشابهتين لإدارة حالة الإرسال والمحرك في `processor_engine.go` و`ufis_posting.go`.
- **الهدف الذي تحققه:** استخراج آلية الإرسال والتحقق من حالة المحرك المشتركة (`EngineSubmitter` / `commandExecutor`) داخل `internal/orchestration` لتقليل التكرار وتسهيل عزل أو إيقاف مسار `P2` مستقبلاً.
- **نطاق المهمة:** إعادة هيكلة داخلية ضمن `internal/orchestration/` (`processor_engine.go`, `ufis_posting.go`, `ufis_processor.go`, `processor.go`) دون تغيير السلوك الخارجي أو العقود.
- **خطوات التنفيذ:**
  1. تحديد المنطق المشترك لـ `GetStatus` + `CircuitBreaker` + `Submit` + معالجة `DeadlineExceeded` / `InProgress`.
  2. استخراج مساعد داخلي مشترك (`executeEngineCommand` أو ما يماثله) وتغذيته من المسارين.
  3. التحقق عبر الاختبارات الحالية واختبارات العقود من تطابق السلوك 100%.
- **الاعتماديات:** `P2` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [ ] تقليل تكرار منطق استدعاء المحرك ومعالجة الأخطاء الغامضة بين `processor_engine.go` و`ufis_posting.go`.
  - [ ] عدم كسر أي اختبار في `internal/orchestration` أو `tests/contract`.
- **ملاحظة التوازي:** تتابعية قبل `P3-02` لضمان استقرار الكود قبل فحص اللياقة النهائي.

#### `P3-02` — التحقق من فهرسة القافلة، قواعد اللياقة الآلية، وتحديث التوثيق (`ARCH-007`, `ARCH-008`)

- **المشكلة التي تحلها:** غياب التحقق الموثق من خطة تنفيذ استعلام القافلة (`ClaimNext`)، وغياب قاعدة منع `os.Getenv` في `cmd/*`، وانحراف رقم المراجعة المرجعي في `CURRENT_PROJECT_STATUS.md`.
- **الهدف الذي تحققه:** إغلاق الفجوات التحققية والتوثيقية، وتثبيت قواعد اللياقة المعمارية الجديدة في CI.
- **نطاق المهمة:** يشمل `tests/contract/architecture_boundaries_test.go`، وفحص `EXPLAIN ANALYZE` (عند توفر PostgreSQL، وإلا توثيق ذلك صراحةً كقيد بيئي دون افتعال نتيجة)، وتحديث `CURRENT_PROJECT_STATUS.md`.
- **خطوات التنفيذ:**
  1. إضافة قاعدة في `architecture_boundaries_test.go` تمنع استدعاء `os.Getenv` في `cmd/*`.
  2. تشغيل فحص `EXPLAIN ANALYZE` على استعلام `ClaimNext` في بيئة PostgreSQL اختبارية (أو تسجيل تعذره بوضوح في حال غياب قاعدة البيانات).
  3. تحديث `CURRENT_PROJECT_STATUS.md` ليعكس المراجعة الحالية ونتائج الإصلاحات.
- **الاعتماديات:** `P2` (اكتمال جميع مهامها واعتماد المرحلة)، `P3-01`.
- **معايير القبول:**
  - [ ] نجاح `go test -race -count=1 ./tests/contract`.
  - [ ] توثيق نتيجة فحص `ClaimNext` (أو سبب تعذر التشغيل البيئي بصدق).
  - [ ] تطابق `CURRENT_PROJECT_STATUS.md` مع حالة المستودع.

---

## 4. الاعتماديات والتوازي

### 4.1 خريطة الاعتماديات

| المهمة | تعتمد على |
| --- | --- |
| `P1-01` | لا شيء |
| `P1-02` | لا شيء |
| `P2-01` | `P1` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P2-02` | `P1` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P2-03` | `P1` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P3-01` | `P2` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P3-02` | `P2` (اكتمال جميع مهامها واعتماد المرحلة)، `P3-01` |

### 4.2 مجموعات التنفيذ المتوازي المرشحة

| المجموعة | المهام | اعتمادياتها | التداخل والقيود | حالة السماح بالتوازي |
| --- | --- | --- | --- | --- |
| `G-P1` | `P1-01`، `P1-02` | لا توجد علاقة اعتماد بينهما | حزم منفصلة تماماً (`cmd/admin`, `cmd/worker`, `internal/admin` مقابل `internal/orchestration`) | **مسموح (SAFE)** بعد اجتياز بوابات `G0`–`G3` |
| `G-P2` | `P2-01`، `P2-02`، `P2-03` | تبدأ بعد اعتماد `P1` | `P2-01` تلمس `admin` و`persistence/admin` و`persistence/ufis`؛ `P2-02` تلمس `outbox_store.go` و`migrations/000017`؛ `P2-03` تلمس `lifecycle_store.go` و`config.go` و`bootstrap.go` | **مسموح بشروط (CONDITIONAL)** — ملفات منفصلة لكن يتطلب دمجاً منسقاً قبل `P3` |
| `G-P3` | `P3-01`، `P3-02` | تبدأ بعد اعتماد `P2` | `P3-02` تعتمد على إتمام `P3-01` | **تتابعي (SEQUENTIAL)** |

### 4.3 ملكية الملفات والتنسيق والدمج

| المهمة | الملفات/الحزم التي تملك حق تعديلها | الملفات المشتركة المحظور تعديلها دون تنسيق | مسؤول التنسيق/الدمج |
| --- | --- | --- | --- |
| `P1-01` | `cmd/admin/main.go`, `cmd/worker/main.go`, `internal/admin/*` | `internal/orchestration/*`, `internal/config/config.go` | منسق التنفيذ الرئيسي |
| `P1-02` | `internal/orchestration/ufis_posting.go`, `internal/orchestration/ufis_processor_test.go` | `cmd/*`, `internal/admin/*` | منسق التنفيذ الرئيسي |
| `P2-01` | `internal/admin/port/*`, `internal/admin/*`, `internal/persistence/postgres/{admin,ufis}/*`, `tests/contract/architecture_boundaries_test.go` | `internal/persistence/postgres/ingestion/*`, `migrations/*` | منسق التنفيذ الرئيسي |
| `P2-02` | `migrations/000017_*`, `internal/reliability/outbox.go`, `internal/persistence/postgres/ingestion/outbox_store.go` | `lifecycle_store.go`, `tests/contract/architecture_boundaries_test.go` | منسق التنفيذ الرئيسي |
| `P2-03` | `internal/persistence/postgres/ingestion/lifecycle_store.go`, `internal/orchestration/processor.go`, `internal/config/config.go`, `cmd/worker/bootstrap.go` | `outbox_store.go`, `internal/admin/*` | منسق التنفيذ الرئيسي |
| `P3-01` | `internal/orchestration/*` | `tests/contract/architecture_boundaries_test.go` | منسق التنفيذ الرئيسي |
| `P3-02` | `tests/contract/architecture_boundaries_test.go`, `CURRENT_PROJECT_STATUS.md` | ملفات الإنتاج في `cmd/` و`internal/` | منسق التنفيذ الرئيسي |

---

## 5. اعتماد المراحل وإدارة التغييرات

### 5.1 معايير اعتماد المرحلة

| المرحلة | معايير الاعتماد الإلزامية | الدليل المطلوب |
| --- | --- | --- |
| `P1` | اكتمال `P1-01` و`P1-02`، وجود `ARD-P1-01.md` و`ARD-P1-02.md`، نجاح `go vet ./...` و`go test -race -count=1 ./...` و`./tests/contract`، ومراجعة مستقلة لـ `P1-02` | تقارير `ARD`، مخرجات الاختبارات الفعلية، وتقرير المراجعة المستقلة |
| `P2` | اكتمال `P2-01..P2-03` وملفات `ARD`، نجاح `go vet ./...` و`go test -race -count=1 ./...`، تحقق قواعد الحدود في `tests/contract`، وفحص هجرة `000017` (`up`/`down`) | تقارير `ARD`، مخرجات `go test`، وسجل هجرة SQL |
| `P3` | اكتمال `P3-01..P3-02` وملفات `ARD`، نجاح البناء والاختبارات الكاملة بعد الدمج، وتحديث `CURRENT_PROJECT_STATUS.md` | تقارير `ARD`، سجل `go test -race`، وتقرير الإغلاق |

### 5.2 سجل اعتماد المراحل

| المرحلة | الحالة | تاريخ التحقق | الأدلة والنتائج | النواقص/المخاطر |
| --- | --- | --- | --- | --- |
| `P1` | معتمدة رسمياً | 2026-12-08 | اكتمال P1-01/P1-02؛ نجاح go vet وgo test -race؛ استقلال Admin عن حالة Worker محقق؛ مسار UFIS الجديد وRecovery متحققان | لا يوجد؛ EXPLAIN لا ينطبق على P1 |
| `P2` | معتمدة | 2026-12-08 | اكتمال P2-01/P2-02/P2-03؛ نجاح `go vet ./...` و`go test -race -count=1 ./...`؛ قواعد حدود الاختبار تنجح؛ fixtures تطبق migration 000017؛ فحص مستقل نهائي: PASS بعد إغلاق فجوة قوائم الترحيل | لا يوجد قفل اعتماد؛ الخطر المتبقي موثق في تقرير P2 |
| `P3` | معتمدة رسمياً | 2026-12-08 | اكتمال P3-01/P3-02؛ نجاح `go vet ./...` و`go test -race -count=1 ./...`؛ نجاح اختبارات orchestration وcontract؛ قاعدة cmd env نافذة؛ migration 000017 موجودة؛ فحص EXPLAIN للـ Postgres مسجل NOT_RUN وفق قاعدة الخطة لعدم توفر DSN | لا يوجد اختبار PostgreSQL حي في الجلسة؛ يتطلب تشغيل EXPLAIN عند توفر البيئة، دون أي نتيجة أداء مفترضة |

### 5.3 سجل تغييرات الخطة

| المعرّف | التاريخ | التغيير وسببه | الأثر على النطاق/الاعتماديات/التوازي/المخاطر | الموافقة | الحالة |
| --- | --- | --- | --- | --- | --- |
| `CHG-001` | 2026-12-08 | إنشاء خطة المعالجة المعمارية المبدئية استناداً إلى `ARCHITECTURE_AUDIT_REPORT_AR.md` | تأسيس المراحل `P1..P3` والمهام `P1-01..P3-02` | معتمد كخطة أولية | مطبق |
| `CHG-002` | 2026-12-08 | اعتماد المرحلة P2 بعد تحقق P2-01 وP2-02 وP2-03 وإغلاق فجوة تطبيق migration 17 في fixtures المعزولة | اعتماد P2 وفتح الباب لإجراءات P3 اللاحقة | معتمد رسمياً | مطبق |
| `CHG-003` | 2026-12-08 | اعتماد P3 بعد توحيد بوابة المحرك وتوسيع لياقة `cmd/*` وتحديث التوثيق | إغلاق إجراءات P3 للمنفذ المتاح؛ EXPLAIN بـ PostgreSQL يبقى `NOT_RUN` صراحةً دون ادعاء بنتيجة | معتمد رسمياً | مطبق |
| `CHG-004` | 2026-12-08 | إغلاق مراجعة الاعتماد وتصحيح تناقض حالات P1/P2؛ تثبيت إصلاحات القاطع وتسليم النتائج للخط الساخن | اعتماد P1 رسمياً بعد اكتمال P1-01/P1-02؛ منع تسجيل الإرسال الوهمي عند فتح القاطع؛ منع التحرير المكرر لفتحة Probe | معتمد رسمياً | مطبق |
