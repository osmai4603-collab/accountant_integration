# دليل بوابات السلامة (`G0`–`G8`) وعقد التسليم (`execution-safety` v2.0.0)

> [!NOTE]
> **وثيقة مؤرشفة:** هذا الدليل تابع لخطة مكتملة. راجع [الخطة الرئيسية](../architecture_remediation_v2_impl_plan.md) و[حالة المشروع المعتمدة](../../../../CURRENT_PROJECT_STATUS.md).

- **المرجع:** [execution-safety/SKILL.md](../../../../.agent/skills/execution_plan_safety/execution-safety/SKILL.md) و[execute-plan-lifecycle/SKILL.md](../../../../.agent/skills/execution_plan_safety/execute-plan-lifecycle/SKILL.md)
- **إصدار عقد التسليم:** `handoff_schema_version: "1.0"`

---

## 1. مصفوفة مخاطر التنفيذ وبوابات التوقف الإلزامية

| المهمة | مستوى المخاطرة | سبب التصنيف | الحماية الإلزامية قبل التعديل | المراجعة المستقلة المطلوبة (`G6`) |
| --- | --- | --- | --- | --- |
| `P1-01` | `MEDIUM` | تعديل نقاط الدخول وجاهزية Kubernetes (`cmd/admin`, `cmd/worker`) | فحص `git status` + تشغيل خط أساس `go test ./cmd/admin ./cmd/worker` | مراجعة مسار `Replay` عند توقف `worker` |
| `P1-02` | `HIGH` | تعديل منطق الإرسال المحاسبي للمحرك (`ufis_posting.go`) | حفظ خط أساس `go test ./internal/orchestration ./tests/contract` | **إلزامية:** التحقق من عدم إمكانية الإرسال المكرر عند الاستئناف |
| `P2-01` | `MEDIUM` | إعادة هيكلة حزم واستيرادات `internal/admin` و`persistence` | التحقق من عدم وجود تعديلات متوازية على `admin` | التحقق من خلو `internal/admin/port` من `net/http` |
| `P2-02` | `HIGH` | هجرة قاعدة بيانات (`000017`) وتعديل عقد `OutboxStore` | التحقق من تسلسل الهجرات (`000016` -> `000017`) وإعداد `up`/`down` | **إلزامية:** فحص توافق الترقية المتدرجة (`DEFAULT 0`) |
| `P2-03` | `MEDIUM` | تعديل `LifecycleStore.Transition` وإعدادات `config.go` | تدقيق كل مستدعي `Transition` قبل إزالة الشروط الضمنية | مراجعة اكتمال ضبط `RecordAttempt`/`RecordSubmission` |
| `P3-01` | `HIGH` | إعادة هيكلة مسار الإرسال المشترك في `internal/orchestration` | تجميد تعديلات `P1`/`P2` واعتمادهما أولاً | **إلزامية:** مقارنة السلوك مع `tests/contract` |
| `P3-02` | `LOW` | اختبارات لياقة وتوثيق وفحص قراءة `EXPLAIN` | قراءة فقط على قاعدة الاختبار (إن وجدت) | مطابقة المخرجات مع الواقع دون افتعال |

---

## 2. قائمة فحص ما قبل التنفيذ لكل مهمة (`G0`–`G3`)

قبل تعديل أي ملف في أي مهمة، يجب على المنفذ اجتياز البوابات التالية وتوثيقها:

- **`G0 Context`:** تثبيت `task_id`، النطاق المسموح، والملفات المحظورة.
- **`G1 Repository`:** تشغيل `git status --short --branch` وحماية أي تعديل سابق غير مرتبط بالمهمة (مثل التعديل المفتوح في `docs/analysis/proposals/console-architecture-proposal-ar.md`). يُحظر استخدام `git reset --hard` أو `git add -A`.
- **`G2 Ownership`:** التأكد من عدم وجود مهمة متوازية تملك نفس الملفات.
- **`G3 Risk`:** تشغيل خط الأساس (`go vet ./...` و`go test -race -count=1 <packages>`) وتسجيل النتيجة قبل أي تعديل.

---

## 3. قالب سجل البوابات (`G0`–`G8`) لكل مهمة

```markdown
| Gate | الحالة | وقت الفحص | المنفذ | الأمر/الإجراء | رمز الخروج | مرجع الدليل | القيود/الخطوة التالية |
|---|---|---|---|---|---|---|---|
| G0 Context | NOT_RUN | — | — | — | — | — | — |
| G1 Repository | NOT_RUN | — | — | — | — | — | — |
| G2 Ownership | NOT_RUN | — | — | — | — | — | — |
| G3 Risk | NOT_RUN | — | — | — | — | — | — |
| G4 Change | NOT_RUN | — | — | — | — | — | — |
| G5 Verification | NOT_RUN | — | — | — | — | — | — |
| G6 Independent Review | NOT_RUN | — | — | — | — | — | — |
| G7 Integration | NOT_RUN | — | — | — | — | — | — |
| G8 Handoff | NOT_RUN | — | — | — | — | — | — |
```

---

## 4. قالب عقد التسليم (`Inter-Skill Handoff Contract` v1.0)

يُعبأ هذا العقد عند تسليم كل مهمة من `execution-safety` إلى `execute-plan-lifecycle` قبل إنشاء `docs/ard/ARD-<task-id>.md` وتغيير الحالة إلى `منفذة`:

```yaml
schema_version: "1.0"
skill_version: "2.0.0"
task_id: "<P1-01 | P1-02 | P2-01 | P2-02 | P2-03 | P3-01 | P3-02>"
phase_id: "<P1 | P2 | P3>"
scope:
  included: []
  excluded: []
changed_files: []
preserved_preexisting_changes:
  - "docs/analysis/proposals/console-architecture-proposal-ar.md"
gate_results: []
risk:
  score: null
  level: "<LOW|MEDIUM|HIGH>"
  factors: {}
parallelism:
  classification: "<SAFE|CONDITIONAL|SEQUENTIAL>"
  ownership: []
  constraints: []
evidence: []
tests: []
independent_review:
  required: true
  reviewer: "<reviewer>"
  result: "<PASS|FINDINGS|NOT_AVAILABLE>"
  findings: []
integration:
  pre_merge: []
  post_merge: []
blockers: []
known_risks: []
next_step: "<create ARD and update plan status>"
commit:
  id: "<commit-or-unavailable>"
  reason_if_unavailable: "<reason>"
```
