# المرحلة `P1` — فك اقتران العامل وتمرير سياق الفاعل في العكس

> [!NOTE]
> **وثيقة مؤرشفة:** الخطة منفذة ومغلقة. لا تُستخدم كمصدر للحالة الحالية؛ راجع [حالة المشروع المعتمدة](../../../CURRENT_PROJECT_STATUS.md) وسجل الإغلاق [ARD-PA1-01](../../ard/ARD-PA1-01.md) و[ARD-PA1-02](../../ard/ARD-PA1-02.md).

- **الخطة الرئيسية:** [post_audit_remediation_impl_plan.md](post_audit_remediation_impl_plan.md)
- **المرجع المعماري:** `ARCH-001` و`ARCH-002` في [ARCHITECTURE_AUDIT_REPORT_2026-12-07.md](../analysis_reports/ARCHITECTURE_AUDIT_REPORT_AR.md)

---

## `P1-01` — فصل حلقة Outbox عن Inbox وإضافة تزامن محدود للعامل (`ARCH-001`)

1. **المشكلة التي تحلها:** في [cmd/worker/main.go](../../../cmd/worker/main.go) تُحصر معالجة الدفعات في `batchSlot := make(chan struct{}, 1)`، وفي [cmd/worker/outbox_runner.go](../../../cmd/worker/outbox_runner.go) تُعالج أحداث `inbox_events` تسلسلياً (حتى 50 حدثاً بمهلة `30s` للحدث) ثم تليها رسائل `outbox_messages` تسلسلياً (حتى 50 رسالة بمهلة `10s`). هذا يسبب حجب رأس الطابور (`Head-of-Line Blocking`) حتى `1500s` في أسوأ الحالات ويحرم Outbox من الإرسال عند بطء المحرك.
2. **الهدف الذي تحققه:** فصل حلقة `OutboxRelay` لتعمل في goroutine ومجدول مستقلين عن حلقة `inbox_events`، وإضافة معامل تزامن محدود قابل للتهيئة (`WORKER_CONCURRENCY`، افتراضياً `1` أو قيمة آمنة مرتبطة بمسبح DB) دون إخلال بأقفال `SKIP LOCKED` أو الإيقاف التدريجي الآمن (`Drain` + `ShutdownGrace`).
3. **نطاق المهمة:**
   - *يشمل:* `internal/config/config.go`، `internal/config/config_test.go`، `cmd/worker/main.go`، `cmd/worker/outbox_runner.go`، `cmd/worker/bootstrap.go`، و`cmd/worker/main_test.go`.
   - *لا يشمل:* تعديل `internal/persistence/postgres/ingestion/lifecycle_store.go` أو `outbox_store.go` أو منطق `internal/orchestration`.
4. **خطوات التنفيذ:**
   1. إضافة حقل `WorkerConcurrency` (`WORKER_CONCURRENCY`، الافتراضي `2` أو `1` مع تحقق أن القيمة موجبة ومحدودة) في `internal/config/config.go` مع اختباره في `config_test.go`.
   2. فصل حلقة `OutboxRelay` في `cmd/worker/main.go` إلى goroutine مستقل بمؤقت خاص و`outboxSlot` بسعة `1` (أو محدود) يتشارك نفس `wg` و`batchCtx` والإيقاف التدريجي عند `SIGTERM`.
   3. دعم تشغيل حتى `WorkerConcurrency` دفعة/عامل متزامن لـ `inbox_events` باستخدام `batchSlot := make(chan struct{}, cfg.WorkerConcurrency)`، مع ضمان أمان `pgxpool` في `bootstrap.go`.
   4. كتابة اختبار وحدة/تزامن في `cmd/worker/main_test.go` يثبت استمرار تسليم Outbox أثناء تعليق أو إبطاء معالجة Inbox، واختبار الإيقاف التدريجي الآمن تحت `-race`.
5. **الاعتماديات:** لا شيء.
6. **معايير القبول:**
   - [ ] يعمل `OutboxRelay` في حلقة مستقلة لا تتوقف عندما تكون حلقة `inbox_events` مشغولة أو محجوبة على مهلة المحرك.
   - [ ] يدعم العامل تزامناً محدوداً قابلاً للتهيئة عبر `WORKER_CONCURRENCY` مع رفض القيم غير الصالحة عند التحميل.
   - [ ] تنجح اختبارات `go test -race -count=1 ./internal/config ./cmd/worker` دون سباقات بيانات (`data races`) أو تسرب goroutines عند الإغلاق.

- **ملاحظة التوازي:** تتوازى مع `P1-02` ضمن المجموعة `A`؛ يُمنع تعديل `internal/engine/*` أو `internal/orchestration/*` ضمن هذه المهمة.

---

### `P1-02` — تمرير `Principal` في `ReversalGateway.ReverseEntry` بالتناظر مع `Submit` (`ARCH-002`)

1. **المشكلة التي تحلها:** دالة `SDKGateway.Submit` في [internal/engine/gateway/gateway.go](../../../internal/engine/gateway/gateway.go) ترفق `publicapplication.Principal` في `ctx`، بينما توقيع `ReversalGateway.ReverseEntry` في [internal/engine/port/port.go](../../../internal/engine/port/port.go) لا يقبل `tenantID` أو `actorID` ولا يرفق `Principal` عند استدعاء `g.engine.Ledger().ReverseEntry`، مما يهدد فشل التعويض الآلي لمجموعات UFIS `ATOMIC`.
2. **الهدف الذي تحققه:** توحيد عقد الثقة والهوية بين `EngineGateway.Submit` و`ReversalGateway.ReverseEntry` بحيث يصل `publicapplication.Principal` كاملاً إلى `accountant_engine` أثناء التعويض العكسي.
3. **نطاق المهمة:**
   - *يشمل:* `internal/engine/port/port.go`، `internal/engine/gateway/gateway.go`، `internal/engine/gateway/gateway_test.go`، `internal/orchestration/ufis_posting.go`، `internal/orchestration/ufis_processor_test.go`، و`tests/contract/engine_gateway_contract_test.go`.
   - *لا يشمل:* تعديل `cmd/worker/*` أو `internal/persistence/postgres/*`.
4. **خطوات التنفيذ:**
   1. تحديث `port.ReversalGateway` (عبر إضافة `ReverseCommand` أو معاملات `tenantID, actorID` الصريحة؛ يُفضّل `ReverseCommand` للحفاظ على وضوح العقد) في `internal/engine/port/port.go`.
   2. تحديث `SDKGateway.ReverseEntry` في `internal/engine/gateway/gateway.go` للتحقق من `TenantID` و`ActorID` وإرفاق `publicapplication.WithPrincipal(ctx, publicapplication.Principal{ActorID, TenantID, CompanyIDs})` قبل استدعاء `ReverseEntry` و`GetEntry`.
   3. تحديث مستدعي `p.reversal.ReverseEntry` في `internal/orchestration/ufis_posting.go` (`compensateSet`) لتمرير `item.Envelope.TenantID` ومعرّف الفاعل المعتمد، وتحديث `fakeUFISReversal` في `ufis_processor_test.go`.
   4. إضافة اختبار عقد في `tests/contract/engine_gateway_contract_test.go` و`internal/engine/gateway/gateway_test.go` يتحقق من وصول `Principal` الصحيح في `ctx`.
5. **الاعتماديات:** لا شيء.
6. **معايير القبول:**
   - [ ] يمرر `UFISProcessor.compensateSet` سياق `TenantID` و`ActorID` إلى `ReversalGateway.ReverseEntry`.
   - [ ] يرفق `SDKGateway.ReverseEntry` كائن `publicapplication.Principal` في `ctx` قبل استدعاء `accountant_engine.Ledger().ReverseEntry`.
   - [ ] تنجح اختبارات `go test -race -count=1 ./internal/engine/... ./internal/orchestration ./tests/contract`.

- **ملاحظة التوازي:** تتوازى مع `P1-01` ضمن المجموعة `A`؛ يُمنع تعديل `cmd/worker/*` أو `internal/config/*`.
