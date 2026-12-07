# المرحلة `P2` — بوابات اللياقة المعمارية وتوثيق الحافة وأقل امتياز

> [!NOTE]
> **وثيقة مؤرشفة:** الخطة منفذة ومغلقة. لا تُستخدم كمصدر للحالة الحالية؛ راجع [حالة المشروع المعتمدة](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق [ARD-PA2-01](../../ard/ARD-PA2-01.md) إلى [ARD-PA2-03](../../ard/ARD-PA2-03.md).

- **الخطة الرئيسية:** [post_audit_remediation_impl_plan.md](post_audit_remediation_impl_plan.md)
- **المرجع المعماري:** `ARCH-006` و`ARCH-003` و`ARCH-005` و`ARCH-008` في [ARCHITECTURE_AUDIT_REPORT_2026-12-07.md](../analysis_reports/ARCHITECTURE_AUDIT_REPORT_AR.md)

---

## `P2-01` — إضافة اختبارات حدود الاستيراد المعمارية الآلية في CI (`ARCH-006`)

1. **المشكلة التي تحلها:** لا يوجد حالياً أي اختبار آلي في `tests/contract/` أو `.github/workflows/ci.yml` يتحقق من قواعد العزل المعمارية (مثل حصر استيراد `accountant_engine` في `internal/engine/gateway`، وخلو `internal/contracts` و`internal/engine/port` من التبعيات الداخلية، ومنع `internal/ingestion` من استيراد `internal/connectors`).
2. **الهدف الذي تحققه:** تحويل القواعد المعمارية المعلنة في التوثيق إلى بوابة فحص آلية تفشل البناء في CI فور حدوث أي خرق لحدود الطبقات أو ACL.
3. **نطاق المهمة:**
   - *يشمل:* إنشاء `tests/contract/architecture_boundaries_test.go` والتأكد من تشغيله ضمن خطوة `go test -race -count=1` في `.github/workflows/ci.yml`.
   - *لا يشمل:* تعديل أي حزمة إنتاجية.
4. **خطوات التنفيذ:**
   1. إنشاء `tests/contract/architecture_boundaries_test.go` باستخدام `go/parser` و`go/token` (أو `go list -json`) لفحص جميع ملفات `.go` الإنتاجية (باستثناء `*_test.go`) تحت `cmd/` و`internal/`.
   2. فرض القواعد التالية في الاختبار:
      - لا يجوز لأي حزمة إنتاجية خارج `internal/engine/gateway` استيراد `github.com/osmai4603-collab/accountant_engine/...`.
      - يجب أن تبقى `internal/contracts` و`internal/engine/port` خاليتين من أي استيراد لحزم `internal/*` أخرى.
      - لا يجوز لحزمة `internal/ingestion` استيراد `internal/connectors`.
      - لا يجوز لحزمة `cmd/api` استيراد `internal/orchestration` أو `internal/engine/gateway`.
   3. التحقق من أن `.github/workflows/ci.yml` يشغل `./tests/contract` ضمن خطوة الاختبار، وإضافته صراحةً إن لم يكن مشمولاً بـ `./...` بشكل واضح.
5. **الاعتماديات:** `P1` (اكتمال جميع مهامها واعتماد المرحلة).
6. **معايير القبول:**
   - [x] ينجح `go test -v -count=1 ./tests/contract` على المستودع الحالي.
   - [x] يثبت الاختبار فشله عند محاكاة استيراد محظور (يُزال بعد التحقق).

- **ملاحظة التوازي:** تتوازى مع `P2-02` و`P2-03` ضمن المجموعة `B`؛ تملك حصرياً `tests/contract/architecture_boundaries_test.go` و`.github/workflows/ci.yml`.

---

### `P2-02` — مواءمة توثيق وضبط `RateLimiter` على مستوى الـ Pod وIngress (`ARCH-003`، `ARCH-008`)

1. **المشكلة التي تحلها:** يوثق `README.md:88` الطبيعة المحلية لـ `RetryBudget` و`CircuitBreaker` في العامل (`ARCH-008`)، لكنه لا يوثق أن `RateLimiter` في `cmd/api` و`cmd/admin` محلي أيضاً لكل Pod (`20 RPS` افتراضياً) بينما `hpa.yaml` يتوسع حتى 10 نسخ و`ingress.yaml` يضبط `limit-rps: "100"` عالمياً.
2. **الهدف الذي تحققه:** توثيق نموذج الحماية ذي المستويين (Ingress distributed limit + per-pod `RateLimiter` backstop) بوضوح في `README.md` و`deploy/k8s/configmap.yaml` لمنع سوء الضبط عند النشر أو عند الاستغناء عن Nginx Ingress.
3. **نطاق المهمة:**
   - *يشمل:* `README.md` و`deploy/k8s/configmap.yaml`.
   - *لا يشمل:* تغيير منطق `internal/server/rate_limit.go` أو إضافة Redis.
4. **خطوات التنفيذ:**
   1. فحص `deploy/k8s/configmap.yaml` وإضافة تعليقات وإعدادات صريحة توضح أن `HTTP_RATE_LIMIT_RPS` و`HTTP_RATE_LIMIT_BURST` هما لكل Pod (backstop) وأن الحد العالمي الموزع يُضبط في `deploy/k8s/ingress.yaml`.
   2. تحديث `README.md` (قسم إعدادات دورة الحياة) بمعادلة التحجيم `N × HTTP_RATE_LIMIT_RPS` على غرار معادلة `RETRY_BUDGET_LIMIT` الموثقة، مع التنبيه لحالة التشغيل خلف Load Balancer دون Ingress rate-limiting.
5. **الاعتماديات:** `P1` (اكتمال جميع مهامها واعتماد المرحلة).
6. **معايير القبول:**
   - [ ] يوثق `README.md` و`deploy/k8s/configmap.yaml` بوضوح سلوك `RateLimiter` لكل نسخة وعلاقته بـ `ingress.yaml`.
   - [ ] يجتاز `python3 scripts/check_docs_links.py` دون أخطاء روابط أو تنسيق.

- **ملاحظة التوازي:** تتوازى مع `P2-01` و`P2-03` ضمن المجموعة `B`؛ تملك حصرياً `README.md` و`deploy/k8s/configmap.yaml`.

---

### `P2-03` — تقييد صلاحيات `ENGINE_DB_DSN` في `cmd/admin` وفق مبدأ أقل امتياز (`ARCH-005`)

1. **المشكلة التي تحلها:** يتصل `cmd/admin` مباشرةً بقاعدة بيانات المحرك عبر `ENGINE_DB_DSN` لقراءة حالة idempotency فقط (`gateway.OpenEngineStatusSource`)، دون توثيق أو مثال نشر يفصل دور قاعدة بيانات `admin` (قراءة فقط) عن دور `worker` (قراءة/كتابة/هجرة).
2. **الهدف الذي تحققه:** فصل بيانات اعتماد `ENGINE_DB_DSN` لـ `cmd/admin` عن `cmd/worker` في قوالب النشر ودليل التشغيل بحيث يقتصر مستخدم `admin` على صلاحية `SELECT` على جداول idempotency المطلوبة فقط.
3. **نطاق المهمة:**
   - *يشمل:* `deploy/k8s/secret.example.yaml` و`docs/operations/` (دليل التشغيل/الأمان).
   - *لا يشمل:* تغيير طوبولوجيا SDK داخل `cmd/worker` أو إضافة خدمة RPC جديدة.
4. **خطوات التنفيذ:**
   1. فحص `deploy/k8s/secret.example.yaml` و`deploy/k8s/admin-deployment.yaml` للتحقق من أسماء المفاتيح المستخدمة.
   2. إضافة مفتاح/توصية واضحة (أو فصل `ENGINE_ADMIN_READONLY_DB_DSN` اختيارياً مع الإبقاء على التوافق الخلفي إن لزم، أو توثيق دور PostgreSQL المخصص للقراءة فقط لـ `admin` في `secret.example.yaml` و`docs/operations/`).
   3. توثيق أوامر PostgreSQL الدنيا (`GRANT SELECT ON ...`) في دليل التشغيل لضمان عدم حصول `Control Plane` على صلاحية كتابة أو تعديل مخطط في قاعدة المحرك.
5. **الاعتماديات:** `P1` (اكتمال جميع مهامها واعتماد المرحلة).
6. **معايير القبول:**
   - [ ] توثق قوالب الأسرار ودليل التشغيل فصل دور القراءة فقط لـ `cmd/admin` على قاعدة `accountant_engine`.
   - [ ] لا تحتوي القوالب على أي أسرار حقيقية، وتبقى صالحة للتحقق البنيوي (YAML validation).

- **ملاحظة التوازي:** تتوازى مع `P2-01` و`P2-02` ضمن المجموعة `B`؛ تملك حصرياً `deploy/k8s/secret.example.yaml` و`docs/operations/`.
