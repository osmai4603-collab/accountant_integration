# المرحلة `P1` — الاحتواء الحرج وموثوقية مسار UFIS

> [!NOTE]
> **وثيقة مؤرشفة:** الخطة والمهام مكتملتان تاريخيًا؛ الحالة المعتمدة في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md)، والأدلة في [docs/ard](../../ard/).

- **المرجع الرئيسي:** [architecture_remediation_impl_plan.md](architecture_remediation_impl_plan.md)
- **هدف المرحلة:** إزالة مخاطر الانسداد الدائم لطوابير `ordering_key` ومنع حلقات إعادة المحاولة غير المحدودة في مسار `UFISProcessor`.

---

## `P1-01` — إزالة انسداد طابور `ordering_key` عند حالة `NO_FINANCIAL_IMPACT`

- **المشكلة التي تحلها:**
  في [lifecycle_store.go](../../../internal/persistence/postgres/ingestion/lifecycle_store.go#L52-L59)، يمنع استعلام `LifecycleStore.ClaimNext` سحب أي حدث يملك `ordering_key` إذا وُجد حدث أقدم بنفس المفتاح وحالته `NOT IN ('POSTED', 'REJECTED')`. وبما أن `NO_FINANCIAL_IMPACT` حالة نهائية صالحة في [lifecycle_fsm.go](../../../internal/contracts/lifecycle_fsm.go#L120-L129)، فإن أي حدث يصل إلى `NO_FINANCIAL_IMPACT` يجمد جميع الأحداث اللاحقة لنفس `ordering_key` إلى الأبد.
- **الهدف الذي تحققه:**
  ضمان عدم حجب الأحداث اللاحقة التي تتشارك `ordering_key` بعد وصول الحدث السابق إلى `NO_FINANCIAL_IMPACT`، مع إبقاء الحجب الصارم عند `TERMINAL_FAILED` و`ENGINE_REJECTED` وفق القرار المعتمد (`CHG-002`).
- **نطاق المهمة:**
  - يشمل: تحديث استعلام `ClaimNext` في `internal/persistence/postgres/ingestion/lifecycle_store.go` إلى `prior.status NOT IN ('POSTED', 'REJECTED', 'NO_FINANCIAL_IMPACT')`، وإضافة اختبار تكامل يثبت عدم الحجب بعد `NO_FINANCIAL_IMPACT` وبقاء الحجب عند `TERMINAL_FAILED` / `ENGINE_REJECTED`.
  - لا يشمل: تعديل آلة الحالة في `internal/contracts/lifecycle_fsm.go` أو مسارات `UFISProcessor`.
- **خطوات التنفيذ:**
  1. تطبيق فحوصات ما قبل التنفيذ في `execution-safety` (`git status`، خط أساس الاختبارات).
  2. تحديث شرط `prior.status NOT IN (...)` في `LifecycleStore.ClaimNext` ليكون `('POSTED', 'REJECTED', 'NO_FINANCIAL_IMPACT')`.
  3. إضافة اختبار تكامل في `internal/persistence/postgres/` (أو `tests/integration/`) يُدخل حدثين بنفس `ordering_key`: الأول ينتهي بـ `NO_FINANCIAL_IMPACT` والثاني `ACCEPTED`، والتحقق من سحب الثاني؛ وحالة ثانية تثبت بقاء الحجب عند `TERMINAL_FAILED` / `ENGINE_REJECTED`.
  4. تنفيذ مراجعة مستقلة (أو مراجعة ذاتية مصرح بها) لـ diff التزامن والاستعلام، ثم تسليم الأدلة لإنشاء `docs/ard/ARD-P1-01.md`.
- **الاعتماديات:** لا شيء (تم حسم القرار في `CHG-002`).
- **معايير القبول:**
  - [x] استعلام `ClaimNext` في `internal/persistence/postgres/ingestion/lifecycle_store.go` يستثني `'NO_FINANCIAL_IMPACT'` من الحالات الحاجزة.
  - [x] اختبار تكامل على PostgreSQL يثبت سحب الحدث اللاحق بنفس `ordering_key` بعد `NO_FINANCIAL_IMPACT`.
  - [x] نجاح `go vet ./...` و`go test -race -count=1 ./internal/persistence/postgres/...` دون تراجع.
  - [x] إتمام المراجعة المستقلة (أو توثيق المراجعة الذاتية) وإنشاء `docs/ard/ARD-P1-01.md`.
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P1-02` ضمن المجموعة `A`؛ يُحظر على `P1-01` تعديل `internal/orchestration/` أو `cmd/worker/`.

---

### `P1-02` — فرض حد المحاولات وميزانية الإعادة وقاطع الدائرة في `UFISProcessor`

- **المشكلة التي تحلها:**
  على عكس المعالج الأساسي في [processor_engine.go](../../../internal/orchestration/processor_engine.go#L67-L89)، لا يملك `UFISProcessor` ([ufis_processor.go](../../../internal/orchestration/ufis_processor.go#L37-L54)) حقول `RetryBudget` أو `CircuitBreaker`، ولا يتحقق في [ufis_posting.go](../../../internal/orchestration/ufis_posting.go#L97-L109) من `item.RetryAttempt+1 >= p.retryPolicy.MaxAttempts` عند استلام `gateway.StatusRetryableFailure`، مما يسمح بحلقة إعادة محاولة لا نهائية دون انتقال إلى `TERMINAL_FAILED` ودون حماية المحرك بقاطع الدائرة.
- **الهدف الذي تحققه:**
  تطبيق نفس ضمانات الموثوقية (سقف `MaxAttempts`، `RetryBudget`، و`CircuitBreaker`) على مسار UFIS أسوةً بالمسار الأساسي.
- **نطاق المهمة:**
  - يشمل: تحديث `UFISProcessorOptions` و`UFISProcessor` في `internal/orchestration/ufis_processor.go` و`internal/orchestration/ufis_posting.go`، وتمرير `retryBudget` و`circuitBreaker` من `cmd/worker/bootstrap.go`، وإضافة اختبارات وحدة في `internal/orchestration/ufis_processor_test.go`.
  - لا يشمل: إعادة هيكلة خط التمهيد المشترك (مؤجلة إلى `P2-02`) أو تعديل `internal/persistence/postgres/`.
- **خطوات التنفيذ:**
  1. تطبيق فحوصات ما قبل التنفيذ في `execution-safety` وتسجيل خط الأساس لاختبارات `internal/orchestration` و`cmd/worker`.
  2. إضافة `RetryBudget *reliability.RetryBudget` و`CircuitBreaker *reliability.CircuitBreaker` إلى `UFISProcessorOptions` مع قيم افتراضية آمنة في `NewUFISProcessor` عند عدم التمرير.
  3. فحص `p.circuit.Allow()` قبل استدعاء `p.engine.Submit` في `processMember` (أو جدولة `RETRY_WAIT` عند فتح الدائرة مع مراعاة حالة العضو والمجموعة)، وتسجيل `RecordSuccess` / `RecordFailure` / `ReleaseProbe` وفق نتيجة المحرك.
  4. في `applyCommandResult` لحالة `StatusRetryableFailure`، التحقق من `item.RetryAttempt+1 >= p.retryPolicy.MaxAttempts` ومن `p.retryBudget.TryAcquire(time.Now())`، والانتقال إلى حالة فشل نهائية مناسبة (`RETRY_ATTEMPTS_EXHAUSTED` / `RETRY_BUDGET_EXHAUSTED`) مع اتساق حالة المجموعة والأب.
  5. تمرير `retryBudget` و`circuitBreaker` في `cmd/worker/bootstrap.go` عند بناء `NewUFISProcessor`.
  6. إضافة اختبارات وحدة في `ufis_processor_test.go` تغطي استنفاد `MaxAttempts`، استنفاد `RetryBudget`، وفتح `CircuitBreaker`، ثم إجراء مراجعة مستقلة وإنشاء `docs/ard/ARD-P1-02.md`.
- **الاعتماديات:** لا شيء.
- **معايير القبول:**
  - [x] `UFISProcessor` يستخدم `RetryBudget` و`CircuitBreaker` المشتركين من `cmd/worker/bootstrap.go`.
  - [x] عند استنفاد `MaxAttempts` أو `RetryBudget` في `StatusRetryableFailure`، يتوقف الحدث عن العودة إلى `RETRY_WAIT` وينتقل لحالة فشل نهائية موثقة.
  - [x] اختبارات `go test -race -count=1 ./internal/orchestration ./cmd/worker` تنجح وتشمل الحالات الجديدة.
  - [x] إتمام المراجعة المستقلة (أو المراجعة الذاتية المصرح بها) وإنشاء `docs/ard/ARD-P1-02.md`.
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P1-01` ضمن المجموعة `A`؛ يُحظر على `P1-02` تعديل `internal/persistence/postgres/` أو `internal/orchestration/processor.go`.
