# المرحلة `P19` — تحسين فهرسة قاعدة البيانات وتحصين الحافة والمؤشرات

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **الخطة الأم:** [production_hardening_and_scale_impl_plan.md](production_hardening_and_scale_impl_plan.md)
- **المهام:** `P19-01`، `P19-02`، `P19-03`
- **اعتماد المرحلة:** تتطلب اكتمال المرحلة `P18` واعتمادها قبل البدء.

---

## تفاصيل المهام

### `P19-01` — إضافة فهرس مركّب لترقيم `inbox_events` (`GAP-007`)

- **المشكلة التي تحلها:** يعتمد استعلام `P17-01` في [admin_store.go](../../../internal/persistence/postgres/admin/admin_store.go) على ترتيب `(received_at DESC, event_id DESC)` ضمن نطاق `(tenant_id, company_id)` دون فهرس مركب مطابق، مما يعرض `GET /admin/v1/events` لتباطؤ المسح والفرز عند تضخم الجدول.
- **الهدف الذي تحققه:** تمكين تنفيذ استعلامات الترقيم بالمؤشر والتصفية الزمنية عبر Index Scan سريع ومستقر.
- **نطاق المهمة:** إنشاء زوج هجرة جديد (`000013_p19_inbox_events_pagination_index.up.sql` و`.down.sql`) وإضافة اختبار تحقق من تطبيق الهجرة والترجيع وخطة التنفيذ (`EXPLAIN`).
- **خطوات التنفيذ:**
  1. تصميم الفهرس المركب على `inbox_events (tenant_id, company_id, received_at DESC, event_id DESC)` (ومراعاة `status` إذا لزم دون تضخيم الفهارس).
  2. كتابة ملفات `up` و`down` في `migrations/` مع مراعاة السلامة التشغيلية (`IF NOT EXISTS` / `IF EXISTS`).
  3. اختبار الهجرة والترجيع واختبار `TestAdminStoreCursorPaginationAndTimeFiltering` والتحقق من `EXPLAIN` على بيانات تجريبية.
- **الاعتماديات:** `P18` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [x] نجاح تطبيق الهجرة `000013` والتراجع عنها (`down`) وإعادة تطبيقها بنجاح.
  - [x] نجاح `go test -race -count=1 ./internal/persistence/postgres` مع `INTEGRATION_DB_DSN`.
  - [x] إثبات استخدام الفهرس في `EXPLAIN` لاستعلام `ListEvents` المرقّم.

---

### `P19-02` — توقيع مؤشر الترقيم (`Cursor`) بـ HMAC في واجهة الإدارة

- **المشكلة التي تحلها:** مؤشر `base64url` الحالي في [handler.go](../../../internal/admin/handler.go) غير موقّع، مما يكشف بنية الحمولة الداخلية ويسمح للعميل بتعديل نقطة البداية عشوائياً داخل نفس الشركة.
- **الهدف الذي تحققه:** حماية سلامة المؤشر (`Integrity`) وإخفاء بنية الترقيم عبر توقيع HMAC-SHA256 مرتبط بنطاق المستأجر والشركة، مع الحفاظ على التوافق الآمن.
- **نطاق المهمة:** يشمل [handler.go](../../../internal/admin/handler.go) و[handler_test.go](../../../internal/admin/handler_test.go) وتمرير مفتاح التوقيع عبر `internal/config/config.go` (أو اشتقاق مفتاح فرعي معزول).
- **خطوات التنفيذ:**
  1. إضافة توقيع HMAC-SHA256 للحمولة المشفرة في `EventCursor` وربطه بـ `tenant_id` و`company_id` المصرح بهما.
  2. التحقق من التوقيع بزمن ثابت (`hmac.Equal`) قبل فك الترميز والوصول إلى قاعدة البيانات، ورفض أي مؤشر معدل بـ `400 INVALID_CURSOR`.
  3. إضافة اختبارات وحدة للتحقق من رفض المؤشر المعدّل أو المنقول بين شركتين/مستأجرين.
- **الاعتماديات:** `P18` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [x] رفض أي مؤشر معدّل أو مصطنع بـ `400 INVALID_CURSOR` قبل استعلام قاعدة البيانات أو كتابة تدقيق.
  - [x] رفض مؤشر صادر لشركة/مستأجر عند استخدامه في شركة/مستأجر آخر.
  - [x] نجاح `go test -race -count=1 ./internal/admin ./cmd/admin`.
- **ملاحظة التوازي:** تسبق مهمة `P20-02` لأن كلتيهما تعدلان `internal/admin/handler.go`.

---

### `P19-03` — دعم الوكلاء الموثوقين (`TRUSTED_PROXIES`) وتوثيق حدود `Rate Limiting` الموزعة

- **المشكلة التي تحلها:** يعتمد [rate_limit.go](../../../internal/server/rate_limit.go) على الذاكرة المحلية لكل نسخة، كما يتطلب استخراج عنوان IP الحقيقي للعميل خلف موازن الأحمال ضبطاً صريحاً للوكلاء الموثوقين لتفادي تزوير ترويسات `X-Forwarded-For`.
- **الهدف الذي تحققه:** استخراج عنوان العميل بأمان خلف موازنات الأحمال الموثوقة، وتوضيح حدود `RateLimiter` المحلي مع توصيف ضبط الحافة الموزعة أمام النسخ المتعددة.
- **نطاق المهمة:** يشمل `internal/server/rate_limit.go`، `internal/server/rate_limit_test.go`، `internal/config/config.go`، و`configs/.env.example`.
- **خطوات التنفيذ:**
  1. إضافة إعداد اختياري `HTTP_TRUSTED_PROXY_CIDRS` في `internal/config/config.go` مع التحقق من صحة CIDRs عند البدء.
  2. تحديث دالة استخراج مفتاح العميل في `rate_limit.go` لاحترام `X-Forwarded-For` / `X-Real-IP` فقط عندما يكون `RemoteAddr` ضمن `TRUSTED_PROXIES`.
  3. إضافة اختبارات وحدة تثبت تجاهل `X-Forwarded-For` من عملاء غير موثوقين واحترامه من الوكيل الموثوق.
- **الاعتماديات:** `P18` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [x] تجاهل ترويسات التوجيه المزورة من مصادر غير موثوقة، واستخدامها بدقة من `TRUSTED_PROXIES`.
  - [x] فشل الإقلاع برسالة واضحة عند إدخال CIDR غير صالح في `HTTP_TRUSTED_PROXY_CIDRS`.
  - [x] نجاح `go test -race -count=1 ./internal/server ./internal/config ./cmd/api ./cmd/admin`.
