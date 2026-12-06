# الخطة التنفيذية — التحصين الإنتاجي وقابلية التوسع (`P18`–`P21`)

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **نوع الخطة:** `production_hardening_and_scale`
- **الغرض:** إغلاق جميع الفجوات الإنتاجية والمعمارية والوظيفية المرصودة في تقرير التقييم، والتحقق الحي من الجاهزية على الالتزام النهائي، وتحسين قابلية الصيانة والتوسع وصولاً إلى الاعتماد الإنتاجي الكامل وفق ضوابط `execute-plan-lifecycle` و`execution-safety`.
- **المرجع:** [PROJECT_EVALUATION_REPORT_AR.md](../../archive/analysis/PROJECT_EVALUATION_REPORT_AR.md) · [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md)
- **تاريخ الإنشاء:** 2026-12-05
- **آخر تحديث:** 2026-12-05

> **تقسيم الخطة:** نظراً لاتساع نطاق العمل عبر 4 مراحل (`P18`–`P21`) و13 مهمة، قُسّمت تفاصيل المهام إلى ملفات مستقلة لكل مرحلة داخل `docs/plans/` مع إبقاء هذه الوثيقة مرجعاً مركزياً للحالة والاعتماديات والتوازي والاعتماد.

---

## 1. المراحل

| المرحلة | الهدف | المهام | الاعتماديات | ملف التفاصيل |
| --- | --- | --- | --- | --- |
| `P18` | إغلاق بوابات التحقق الحي و`CI` والحاويات واعتماد `P17` | `P18-01`، `P18-02`، `P18-03`، `P18-04` | لا شيء | [P18-live-verification-and-ci-gates.md](P18-live-verification-and-ci-gates.md) |
| `P19` | تحسين فهرسة قاعدة البيانات وتحصين الحافة والمؤشرات | `P19-01`، `P19-02`، `P19-03` | `P18` (اكتمال جميع مهامها واعتماد المرحلة) | [P19-database-indexing-and-edge-security.md](P19-database-indexing-and-edge-security.md) |
| `P20` | تفكيك الملفات الكبيرة وتحسين قابلية الصيانة | `P20-01`، `P20-02`، `P20-03` | `P18` (اكتمال جميع مهامها واعتماد المرحلة) | [P20-code-decomposition-and-maintainability.md](P20-code-decomposition-and-maintainability.md) |
| `P21` | قوالب النشر السحابي والتنبيهات والاعتماد الإنتاجي النهائي | `P21-01`، `P21-02`، `P21-03` | `P18`، `P19`، `P20` (اكتمال جميع مهامها واعتماد المراحل) | [P21-deployment-observability-and-production-signoff.md](P21-deployment-observability-and-production-signoff.md) |

---

## 2. حالة المهام

| المهمة | المرحلة | الحالة | الاعتماديات | سبب الحجب/الإجراء المطلوب | ملف ARD |
| --- | --- | --- | --- | --- | --- |
| `P18-01` | `P18` | مكتملة | لا شيء | — | [ARD-P18-01.md](../../ard/ARD-P18-01.md) |
| `P18-02` | `P18` | مكتملة | `P18-01` | — | [ARD-P18-02.md](../../ard/ARD-P18-02.md) |
| `P18-03` | `P18` | مكتملة | `P18-01` | — | [ARD-P18-03.md](../../ard/ARD-P18-03.md) |
| `P18-04` | `P18` | مكتملة | `P18-02`، `P18-03` | — | [ARD-P18-04.md](../../ard/ARD-P18-04.md) |
| `P19-01` | `P19` | مكتملة | `P18` (اكتمال جميع مهامها واعتماد المرحلة) | — | [ARD-P19-01.md](../../ard/ARD-P19-01.md) |
| `P19-02` | `P19` | مكتملة | `P18` (اكتمال جميع مهامها واعتماد المرحلة) | — | [ARD-P19-02.md](../../ard/ARD-P19-02.md) |
| `P19-03` | `P19` | مكتملة | `P18` (اكتمال جميع مهامها واعتماد المرحلة) | — | [ARD-P19-03.md](../../ard/ARD-P19-03.md) |
| `P20-01` | `P20` | مكتملة | `P18` (اكتمال جميع مهامها واعتماد المرحلة) | — | [ARD-P20-01.md](../../ard/ARD-P20-01.md) |
| `P20-02` | `P20` | مكتملة | `P18` (اكتمال جميع مهامها واعتماد المرحلة) | — | [ARD-P20-02.md](../../ard/ARD-P20-02.md) |
| `P20-03` | `P20` | مكتملة | `P18` (اكتمال جميع مهامها واعتماد المرحلة) | — | [ARD-P20-03.md](../../ard/ARD-P20-03.md) |
| `P21-01` | `P21` | مكتملة | `P18`، `P19`، `P20` (اكتمال جميع مهامها واعتماد المراحل) | — | [ARD-P21-01.md](../../ard/ARD-P21-01.md) |
| `P21-02` | `P21` | مكتملة | `P18`، `P19`، `P20` (اكتمال جميع مهامها واعتماد المراحل) | — | [ARD-P21-02.md](../../ard/ARD-P21-02.md) |
| `P21-03` | `P21` | مكتملة | `P21-01`، `P21-02` | — | [ARD-P21-03.md](../../ard/ARD-P21-03.md) |

---

## 3. الاعتماديات والتوازي

### 3.1 خريطة الاعتماديات

| المهمة | تعتمد على |
| --- | --- |
| `P18-01` | لا شيء |
| `P18-02` | `P18-01` |
| `P18-03` | `P18-01` |
| `P18-04` | `P18-02`، `P18-03` |
| `P19-01` | `P18` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P19-02` | `P18` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P19-03` | `P18` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P20-01` | `P18` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P20-02` | `P18` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P20-03` | `P18` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P21-01` | `P18`، `P19`، `P20` (اكتمال جميع مهامها واعتماد المراحل) |
| `P21-02` | `P18`، `P19`، `P20` (اكتمال جميع مهامها واعتماد المراحل) |
| `P21-03` | `P21-01`، `P21-02` |

### 3.2 مجموعات التنفيذ المتوازي المرشحة

| المجموعة | المهام | اعتمادياتها | التداخل والقيود | حالة السماح بالتوازي |
| --- | --- | --- | --- | --- |
| `G1` | `P18-02`، `P18-03` | كلتاهما تعتمدان على `P18-01` | لا تعديل في ملفات الكود؛ `P18-02` تشغّل اختبارات DB الحية و`P18-03` تشغّل `Soak` والحاويات و`govulncheck`، لكنهما قد تتنافسان على قاعدة PostgreSQL واحدة. | مسموح بالتوازي مع عزل قواعد/مخططات الاختبار |
| `G2` | `P19-01`، `P19-02`، `P19-03` | تعتمد على `P18` | حزم منفصلة (`migrations/`، `internal/admin/`، `internal/server/` + `internal/config/`)؛ لا تداخل مباشر في الملفات. | مسموح بالتوازي بعد اعتماد `P18` |
| `G3` | `P20-01`، `P20-02`، `P20-03` | تعتمد على `P18` | **تداخل محتمل بين `P19-02` و`P20-02` في `internal/admin/handler.go`**، وبين `P19-03` و`P20-01` في اختبارات التكامل الكاملة. | `P20-01` و`P20-03` مسموحان بالتوازي مع `P19`؛ **`P20-02` تُنفذ تتابعياً بعد `P19-02`** |
| `G4` | `P21-01`، `P21-02` | تعتمدان على `P18`، `P19`، `P20` | `P21-01` تملك `deploy/` (قوالب النشر)، و`P21-02` تملك `deploy/monitoring/`؛ لا تداخل مباشر. | مسموح بالتوازي بعد اعتماد `P18`–`P20` |

> لا تعني إزالة الاعتماديات أن التوازي آمن تلقائياً؛ يجب تطبيق فحوصات `execution-safety` قبل كل تنفيذ متزامن.

### 3.3 ملكية الملفات والتنسيق والدمج

| المهمة | الملفات/الحزم التي تملك حق تعديلها | الملفات المشتركة المحظور تعديلها دون تنسيق | مسؤول التنسيق/الدمج |
| --- | --- | --- | --- |
| `P18-01` | `tests/e2e/sale_completed_e2e_test.go`، `.github/workflows/ci.yml` | `cmd/`، `internal/` | منسق التنفيذ الرئيسي |
| `P18-02` | مخرجات التحقق فقط (لا تعديل كود إنتاجي) | جميع ملفات الكود | منسق الجودة (`QA`) |
| `P18-03` | مخرجات التحقق والحاويات فقط (لا تعديل كود إنتاجي) | `Dockerfile`، `Makefile` | منسق العمليات (`DevOps`) |
| `P18-04` | `docs/plans/post_evaluation_remediation_impl_plan.md`، `CURRENT_PROJECT_STATUS.md` | ملفات الكود والاختبارات | منسق التنفيذ الرئيسي |
| `P19-01` | `migrations/000013_*`، `internal/persistence/postgres/admin/admin_store_integration_test.go` | `internal/admin/handler.go` | منسق التنفيذ (`persistence`) |
| `P19-02` | `internal/admin/handler.go`، `internal/admin/handler_test.go`، `internal/config/config.go` | `internal/admin/ufis_handler.go`، `internal/admin/connectors.go` | منسق التنفيذ (`admin`) |
| `P19-03` | `internal/server/rate_limit.go`، `internal/server/rate_limit_test.go`، `internal/config/config.go`، `configs/.env.example` | `cmd/api/main.go`، `cmd/admin/main.go` | منسق التنفيذ (`server`) |
| `P20-01` | `cmd/worker/*.go` | `internal/orchestration/`، `internal/reliability/` | منسق التنفيذ (`worker`) |
| `P20-02` | `internal/admin/*.go` (بعد إغلاق `P19-02`) | `internal/persistence/postgres/` | منسق التنفيذ (`admin`) |
| `P20-03` | `internal/persistence/postgres/connector_runtime_store*.go`، `rules_store*.go`، `internal/engine/gateway/*.go` | `internal/contracts/` | منسق التنفيذ (`core`) |
| `P21-01` | `deploy/k8s/` أو `deploy/compose/` | `Dockerfile` | منسق العمليات (`DevOps`) |
| `P21-02` | `deploy/monitoring/` | `internal/observability/` | منسق العمليات (`SRE`) |
| `P21-03` | `docs/references/` (Runbook)، `CURRENT_PROJECT_STATUS.md` | جميع ملفات الكود | منسق الإطلاق الرئيسي |

---

## 4. اعتماد المراحل وإدارة التغييرات

### 4.1 معايير اعتماد المرحلة

| المرحلة | معايير الاعتماد الإلزامية | الدليل المطلوب |
| --- | --- | --- |
| `P18` | نجاح `gofmt` و`CI` المحدث واختبارات PostgreSQL الحية (`tests/integration`, `tests/e2e`, `postgres`, `cmd/api`) و`Soak >= 10,000` و`docker-build`/`docker-smoke` و`govulncheck`، واعتماد `P17` رسمياً. | تقارير `ARD-P18-01`..`ARD-P18-04`، سجلات الاختبار والحاويات و`CI`. |
| `P19` | تطبيق وفحص هجرة فهرس `inbox_events` (`up` و`down`)، وتوقيع `cursor` دون كسر التوافق الخلفي، ودعم `TRUSTED_PROXIES` في `RateLimiter` مع نجاح `go test -race`. | تقارير `ARD-P19-01`..`ARD-P19-03`، خطة استعلام PostgreSQL (`EXPLAIN`)، نتائج `-race`. |
| `P20` | تقليص أحجام الملفات المستهدفة دون أي تغيير في العقود أو السلوك، مع نجاح كامل حزمة الاختبارات (`go test -race` وتكامل PostgreSQL و`tests/contract`). | تقارير `ARD-P20-01`..`ARD-P20-03`، إحصاء الأسطر، نتائج الاختبارات الشاملة. |
| `P21` | اكتمال قوالب `deploy/` ولوحات/قواعد التنبيه، واجتياز `Runbook` ومراجعة القبول النهائي (`EV-01`–`EV-10`)، وتحديث `CURRENT_PROJECT_STATUS.md`. | تقارير `ARD-P21-01`..`ARD-P21-03`، تحقق قوالب النشر، سجل الاعتماد النهائي. |

### 4.2 سجل اعتماد المراحل

| المرحلة | الحالة | تاريخ التحقق | الأدلة والنتائج | النواقص/المخاطر |
| --- | --- | --- | --- | --- |
| `P18` | معتمدة | 2026-12-05 | تقارير [ARD-P18-01.md](../../ard/ARD-P18-01.md)..[ARD-P18-04.md](../../ard/ARD-P18-04.md)؛ نجاح `gofmt`، `OpenAPI`، `go vet`، `go test -race -count=1 ./...`، اختبارات PostgreSQL الحية و`E2E`، `TestP15SoakOutboxMultiWorker` (`10,000` حدث)، `make docker-build && make docker-smoke`، `CI` البعيد (`4746618`)، واعتماد `P17` وإغلاق `GAP-004`–`GAP-006`. | يوصى بتحديث Go المحلي من `1.26.3` إلى `1.26.6+` لإغلاق تحذيرات المكتبة القياسية في `govulncheck` محلياً |
| `P19` | معتمدة | 2026-12-05 | تقارير [ARD-P19-01.md](../../ard/ARD-P19-01.md)..[ARD-P19-03.md](../../ard/ARD-P19-03.md)؛ تطبيق وفحص هجرة `000013` (`up`/`down`/`up`) وإثبات `Index Scan using idx_inbox_events_tenant_company_received_event` في `EXPLAIN` ونجاح `internal/persistence/postgres` (`35/35` على PostgreSQL 16 الحية)، وتوقيع `EventCursor` بـ `HMAC-SHA256` المرتبط بـ `tenant_id`/`company_id`، ودعم `HTTP_TRUSTED_PROXY_CIDRS` في `RateLimiter` مع نجاح `gofmt` و`go vet ./...` و`go test -race -count=1 ./...`. | لا يوجد |
| `P20` | معتمدة | 2026-12-05 | تقارير [ARD-P20-01.md](../../ard/ARD-P20-01.md)..[ARD-P20-03.md](../../ard/ARD-P20-03.md)؛ تفكيك `cmd/worker/main.go` (`179` سطراً، وبقية الملفات `< 300`)، وملفات `internal/admin/` (جميع الملفات الإنتاجية `< 350`)، و`connector_runtime_store` (`250`/`282`) و`rules_store` (`226`/`277`) و`gateway` (`303`/`161`/`26`) مع حصر `accountant_engine` في `internal/engine/gateway` و`cmd/worker`، ونجاح `gofmt` و`go vet ./...` و`go build ./...` و`go test -race -count=1 ./...` واختبارات PostgreSQL الحية (`internal/persistence/postgres` و`tests/integration`). | لا يوجد |
| `P21` | معتمدة | 2026-12-05 | تقارير [ARD-P21-01.md](../../ard/ARD-P21-01.md)..[ARD-P21-03.md](../../ard/ARD-P21-03.md)؛ اكتمال قوالب `deploy/k8s/` و`deploy/compose/docker-compose.prod.yml` مع تحقق `docker compose config` و`yaml.safe_load_all` دون أسرار حقيقية، وقواعد التنبيه ولوحة المراقبة في `deploy/monitoring/` بتطابق `100%` مع `internal/observability`، ودليل التشغيل [production-runbook-ar.md](../../operations/production-runbook-ar.md)، واجتياز التحقق النهائي (`gofmt`، `go vet ./...`، `go build ./...`، `go test -race -count=1 ./...`، اختبارات PostgreSQL 16 الحية و`E2E`، و`make docker-build && make docker-smoke`)، وتحديث [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) إلى `CERTIFIED FOR PRODUCTION`. | لا يوجد |

### 4.3 سجل تغييرات الخطة

| المعرّف | التاريخ | التغيير وسببه | الأثر على النطاق/الاعتماديات/التوازي/المخاطر | الموافقة | الحالة |
| --- | --- | --- | --- | --- | --- |
| `CHG-001` | 2026-12-05 | إنشاء الخطة التنفيذية `P18`–`P21` استناداً إلى تقرير التقييم الشامل | تغطي `P18`–`P21` دون تعديل أو إعادة استخدام لمعرّفات `P1`–`P17` | غير مطلوبة (تأسيس الخطة) | مطبق |
