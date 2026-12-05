# تقرير إغلاق المرحلة `P12` — منظومة الموصلات وإدارة الأنظمة المتصلة

- **التاريخ:** 2026-12-04
- **الحالة:** مكتملة ومتحقق منها؛ اكتملت `P12-01` و`P12-02`.
- **الفرع:** `main`
- **Commit:** لم يُنشأ؛ تغييرات المرحلة باقية في شجرة العمل.
- **الخطة:** [P12-connector-framework-and-system-admin](../archive/plans/P12-connector-framework-and-system-admin.md)
- **السياق البحثي:** [بحث الموصلات وإدارة connected_systems](../archive/analysis/P4_CONNECTOR_FRAMEWORK_AND_SYSTEM_ADMIN_OFFICIAL_RESEARCH_AR.md)

## نتيجة المرحلة

| المهمة | الحالة | المخرجات |
| --- | --- | --- |
| `P12-01` — إدارة `connected_systems` والأسرار | مكتملة ومتحقق منها | مسارات قائمة/إنشاء/فحص/تدوير سر/تعليق/تفعيل في `cmd/admin`؛ تفويض `CONFIG_ADMIN` ونطاق tenant/company؛ تسجيل تدقيق إلزامي قبل وبعد التغييرات؛ قبول مراجع الأسرار فقط دون إظهارها. |
| `P12-02` — إطار الموصلات والسحب والدفعات | مكتملة ومتحقق منها | عقد `Check/Pull/State`، حفظ Checkpoint شرطي ذري، `RESTPullConnector` مع pagination و`Retry-After` وقائمة مضيفين وHTTPS وSSRF protection، مجدول عامل اختياري، ومستورد CSV/JSONL بمطالبة checksum. |
| OAuth2 | مكتمل ومتحقق منه | `client_credentials` وتجديد `refresh_token` مع فرض تدوير الرمز، حفظ access/refresh tokens بـAES-GCM، وقفل PostgreSQL استشاري لمنع تجديد متزامن بين نسخ العامل. |
| Webhook secret rotation | مكتمل ومتحقق منه | قبول المفتاح الحالي والسابق خلال فترة السماح فقط، وحصر مفاتيح المرجع على tenant/company في جسم الحدث؛ يبقى مسار متغير البيئة مدعوماً للأنظمة القديمة غير المهيأة بمراجع أسرار. |

## مسارات الإدارة

تتطلب عمليات القائمة نطاق الشركة في query string، وتتطلب عمليات الكتابة سبباً:

- `GET /admin/v1/connectors/systems?company_id=...`
- `POST /admin/v1/connectors/systems`
- `POST /admin/v1/connectors/systems/{id}/check?company_id=...`
- `POST /admin/v1/connectors/systems/{id}/rotate-secret?company_id=...`
- `POST /admin/v1/connectors/systems/{id}/suspend?company_id=...`
- `POST /admin/v1/connectors/systems/{id}/activate?company_id=...`

ينشئ المسار اتصالاً مع `allowed_ledger_ids` صريحة غير فارغة، ويخزن `secret_ref` خارج قاعدة البيانات. لا تعرض واجهات القراءة أو سجلات التدقيق مراجع الأسرار أو الرموز.

## المخطط وتشغيل الموصلات

- أضيفت `000010_p12_connector_framework` وملف rollback المقابل؛ تحمل الهجرة `previous_secret_ref`, و`secret_grace_until`, و`connector_checkpoints`, و`connector_file_imports`, و`connector_oauth_tokens`.
- شُدّدت `CheckIntegrationSchema` على مخطط P12، وحُدّثت اختبارات الهجرات وfixtures ومسار `cmd/api` التجريبي لتطبيق الهجرات بالترتيب حتى `000010`.
- يظل REST Pull معطلاً افتراضياً. يفعّل بتحديد `CONNECTOR_PULL_INTERVAL` بقيمة موجبة؛ يعيد العامل تحميل الموصلات النشطة ويقبل الأحداث عبر `internal/ingestion` قبل نقل Checkpoint.
- يتطلب موصل REST عنوان HTTPS وقائمة `allowed_hosts`. يمنع عميل الشبكة عناوين IP غير العامة لحظة الاتصال، ويمنع التحويلات؛ كما تُرفض صفحات pagination خارج قائمة المضيفين.
- مرجع مثل `vault/pos` يحل في المحول الافتراضي إلى `CONNECTOR_SECRET_REF_VAULT_POS`. تستطيع البيئات استبدال resolver بمحول KMS/secret manager دون تغيير عقد إدارة الأنظمة.
- رموز OAuth تتطلب `CONNECTOR_TOKEN_ENCRYPTION_KEY` كقيمة base64 لمفتاح 32 بايت. مرجع سر العميل ورمز التحديث الابتدائي يمران عبر resolver ولا يحفظان داخل إعدادات الموصل.
- مستورد الملفات يدعم CSV وJSONL عبر واجهة داخلية، مع claim ذي lease وتسجيل SHA-256 لمنع تكرار الملف؛ لم يُضف endpoint لرفع الملفات ولا دعم Parquet ضمن P12.

## أدلة التحقق

- `INTEGRATION_DB_DSN='postgres:///postgres?host=/var/run/postgresql' ENGINE_DB_DSN='postgres:///postgres?host=/var/run/postgresql' go test -race -p 1 -count=1 ./...` — ناجح، بما في ذلك اختبارات PostgreSQL الحية وE2E وintegration.
- `go build ./...` — ناجح.
- `git diff --check` — ناجح.
- شملت اختبارات P12 مسارات HTTP الإدارية والتدقيق وRBAC، المفتاحين أثناء/بعد grace، checkpoint بعد قبول الدفعة فقط، استعادة الحالة، pagination/منع SSRF، checksum والتكرار، تدوير OAuth وتشفير الرموز، وهجرات rollback/reapply.
- استُخدم `-p 1` للتشغيل النهائي لتفادي تداخل DDL بين حزم اختبارات المحرك التي تشترك في قاعدة PostgreSQL المحلية؛ اكتمل التشغيل المتسلسل بلا إخفاقات.

## الاعتماديات والتوازي

| المسار | المهام | الاعتمادية |
| --- | --- | --- |
| A | إدارة النظام وتدوير HMAC وتدقيق `cmd/admin` | يعتمد على صلاحيات دفاتر `P9-01`؛ يملك مساراً واحداً للهجرة `000010`. |
| B | عقود الموصل وREST/SSRF وOAuth2 وCSV/JSONL | مستقل عن معظم A ويمكن تنفيذه بالتوازي بعد تثبيت عقد connector. |
| C | Checkpoints/tokens/import store وربط العامل بالـInbox | يحتاج مخطط P12 وعقد Pull المستقرين؛ يمكن تطوير store وwiring بالتوازي بعد تحديدهما. |
| أخير | اختبارات DB وE2E، فحص race/build، التوثيق | بعد دمج A وB وC. |

## حالة المستودع وملاحظة rollback

- حُدثت خطة P12 و[README](../../README.md) ودليلا تشغيل UFIS ليعكسا الهجرة المطلوبة وحالة المرحلة المكتملة وإعداداتها.
- شجرة العمل على `main` غير ملتزمة. لم يُنشأ commit.
- تنفيذ rollback للهجرة `000010` يحذف بيانات Checkpoints وchecksums ورموز OAuth المخزنة؛ صدّر/أعد تهيئة هذه البيانات وفق إجراء التشغيل قبل rollback.
