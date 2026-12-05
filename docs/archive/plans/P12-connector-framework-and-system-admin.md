# تفاصيل المرحلة `P12` — منظومة الموصلات وإدارة `connected_systems` (`Connector Framework & System Admin`)

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **الحالة:** مكتملة ومتحقق منها بتاريخ 2026-12-04؛ اكتملت `P12-01` و`P12-02`.
- **تقرير الإغلاق:** [P12-completion-report.md](../../ard/P12-completion-report.md)
- **المرجع البحثي:** [P4_CONNECTOR_FRAMEWORK_AND_SYSTEM_ADMIN_OFFICIAL_RESEARCH_AR.md](../../analysis/P4_CONNECTOR_FRAMEWORK_AND_SYSTEM_ADMIN_OFFICIAL_RESEARCH_AR.md)
- **هدف المرحلة:** بناء إطار موحد للموصلات (`Webhook`, `API Pull`, `Batch Import`, `OAuth2`) وتمكين إدارة دورة حياة الأنظمة المتصلة (`connected_systems`) وأسرارها وحالتها من `cmd/admin` بحوكمة `RBAC/SoD/Audit`.
- **الاعتماد على المرحلة السابقة:** `P8` (معتمدة) و`P9-01` (تقييد `allowed_ledger_ids` في `connected_systems`).

---

## `P12-01` — واجهات إدارة `connected_systems` وتدوير الأسرار في `cmd/admin`

- **حالة المهمة:** مكتملة ومتحقق منها.

1. **المشكلة التي تحلها:** لا توجد نقاط نهاية في `cmd/admin` لتسجيل الأنظمة المتصلة (`connected_systems`) أو ربطها بالدفاتر المسموحة أو تدوير مفاتيح `HMAC` أو إيقاف الاتصال، مما يضطر المشغلين لتعديل قاعدة البيانات يدوياً.
2. **الهدف الذي تحققه:** توفير API إداري محكوم بـ `RBAC + SoD + Append-Only Audit` لإدارة دورة حياة الأنظمة المتصلة وتدوير الأسرار مع نافذة تداخل (`Dual-Key Grace Window`) وفق `NIST SP 800-57`.
3. **نطاق المهمة:**
   - *داخل النطاق:* `migrations/*` (دعم المفتاح الثانوي ونافذة التداخل)، `internal/admin/*`، `internal/persistence/postgres/*`، و`internal/connectors/webhook.go` (التحقق المزدوج أثناء التدوير).
   - *خارج النطاق:* بناء موصلات السحب الخارجي (في `P12-02`).
4. **خطوات التنفيذ:**
   1. إضافة هجرة SQL لدعم تدوير الأسرار المزدوج (`previous_secret_ref`, `secret_grace_until`) وحالة الموصلات.
   2. إضافة نقاط نهاية في `internal/admin/`:
      - `GET /admin/v1/connectors/systems` و`POST /admin/v1/connectors/systems` (تسجيل النظام وربطه بـ `tenant_id`, `company_id`, `allowed_ledger_ids`).
      - `POST /admin/v1/connectors/systems/{id}/rotate-secret` (تدوير مع نافذة تداخل).
      - `POST /admin/v1/connectors/systems/{id}/suspend` و`activate`.
   3. تحديث [internal/connectors/webhook.go](../../../internal/connectors/webhook.go) لقبول التوقيع بالمفتاح الأساسي أو بالمفتاح السابق طالما أن `now < secret_grace_until`.
   4. فرض `RBAC` (`RoleConfigAdmin`) وتسجيل جميع التغييرات في `audit_records` دون طباعة الأسرار في أي سجل.
5. **الاعتماديات:** `P9-01`.
6. **معايير القبول:**
   - [x] نجاح تسجيل اتصال وتعديل حالته وتدوير سره عبر HTTP في `cmd/admin` مع سجل تدقيق إلزامي.
   - [x] نجاح التحقق من Webhook بالمفتاحين القديم والجديد خلال نافذة التداخل ورفض القديم بعد انتهائها.
   - [x] نجاح `go test -race ./internal/admin/... ./internal/connectors/...` ضمن تشغيل مجموعة الاختبارات الكاملة.

---

## `P12-02` — بناء `Connector Framework` (`Check`, `Pull`, `State/Cursor`, `Batch`, `OAuth2`)

- **حالة المهمة:** مكتملة ومتحقق منها.

1. **المشكلة التي تحلها:** يقتصر `internal/connectors/` حالياً على `webhook.go`، ولا يدعم السحب الدوري من واجهات `POS/ERP` أو استيراد الملفات الدفعية أو مصادقة `OAuth 2.0`.
2. **الهدف الذي تحققه:** إنشاء إطار موحد للموصلات يتبع بروتوكول `Airbyte` (`Check / Read / State`) ومعايير `OAuth 2.0 (RFC 6749 / RFC 9700)` ويسلّم جميع الحمولات عبر منفذ `internal/ingestion` دون تجاوز `Inbox` و`Idempotency`.
3. **نطاق المهمة:**
   - *داخل النطاق:* `migrations/*` (جدول `connector_checkpoints` لحفظ الـ `Cursor`)، `internal/connectors/*`، وربط مجدول السحب الاختياري.
   - *خارج النطاق:* كتابة محولات التطبيع القطاعية (مغطاة في `P10`).
4. **خطوات التنفيذ:**
   1. تعريف عقود الموصل في `internal/connectors/framework.go`: `Check(ctx)` و`Pull(ctx, state) (Batch, NewState, error)`، مع `CheckpointStore` ذري في PostgreSQL.
   2. تنفيذ `OAuth2TokenManager` (`Client Credentials` + `Refresh Token Rotation` وفق `RFC 9700`) مع حفظ آمن للرموز وتجديدها تلقائياً قبل الانتهاء.
   3. تنفيذ موصل `RESTPullConnector` (يدعم Pagination، و`Rate Limit / Retry-After`، و`SSRF-safe HTTP client` من `P9-02`) وموصل `BatchFileImporter` (تحقق Checksum لمنع تكرار الملف).
   4. إضافة نقطة `POST /admin/v1/connectors/systems/{id}/check` في `cmd/admin` لاختبار جاهزية الاتصال.
5. **الاعتماديات:** `P9-02`, `P12-01`.
6. **معايير القبول:**
   - [x] إثبات عدم تقدم الـ`Checkpoint` عند فشل قبول سجل، واستئناف الدفعة من الحالة المحفوظة بعد نجاح القبول.
   - [x] إثبات رفض عناوين IP غير العامة، المضيفين غير المسموحين، والتحويلات في موصل السحب.
   - [x] نجاح `go test -race ./internal/connectors/... ./internal/admin/...` ضمن تشغيل مجموعة الاختبارات الكاملة.

## الاعتماديات والتوازي

| المسار | المهام | الاعتمادية |
| --- | --- | --- |
| A | إدارة `connected_systems`، تدوير أسرار HMAC، وسجل التدقيق في `cmd/admin` | يعتمد على `P9-01`؛ الهجرة `000010` يملكها مسار واحد لتفادي تعارض DDL. |
| B | عقود الموصل، REST Pull وSSRF، OAuth2، ومستورد CSV/JSONL | يمكن تطويرها بالتوازي مع A باستخدام عقود connector ثابتة؛ لا يحتاج كل مكوّن انتظار واجهات الإدارة. |
| C | Checkpoints/ملفات/رموز PostgreSQL وربط العامل بالـInbox | يعتمد على مخطط `000010` وعلى عقد `PullRunner`؛ يبدأ بعد تثبيت واجهات A وB. |
| أخير | اختبارات PostgreSQL وE2E وrace والبناء، توثيق الإعداد وتقرير الإغلاق | بعد اكتمال A وB وC. |

## نتائج التنفيذ والحدود التشغيلية

- تضيف الهجرة `000010_p12_connector_framework` حقول التداخل وجدول الـcheckpoints وسجل checksums وجدول رموز OAuth المشفرة.
- لا تقبل واجهات الإدارة السر نفسه؛ تقبل `secret_ref` فقط. المحول الافتراضي يحل المراجع من متغيرات `CONNECTOR_SECRET_REF_*` ويمكن استبداله بمحول مخزن أسرار مناسب للبيئة.
- يبدأ مجدول REST Pull فقط عند ضبط `CONNECTOR_PULL_INTERVAL` بقيمة موجبة؛ يعيد تحميل الموصلات النشطة ويعيد كل سجل إلى `internal/ingestion` قبل حفظ الحالة.
- يدعم مستورد الملفات `CSV` و`JSONL` والتحقق من `SHA-256`. لا يوجد رفع ملفات HTTP ولا دعم Parquet ضمن هذه المرحلة.
- تتطلب رموز OAuth2 قيمة `CONNECTOR_TOKEN_ENCRYPTION_KEY` بصيغة base64 لمفتاح 32 بايت. تدعم الإعدادات `client_credentials` أو `refresh_token` الدوار، ويُخزن الرمز مشفراً في PostgreSQL.
