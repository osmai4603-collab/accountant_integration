# المرحلة `P17` — استكمال التحسينات الوظيفية وحماية الحافة

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **الخطة الأم:** [post_evaluation_remediation_impl_plan.md](post_evaluation_remediation_impl_plan.md)
- **المهام:** `P17-01`، `P17-02`، `P17-03`
- **اعتماد المرحلة:** تتطلب اكتمال المرحلتين `P15` و`P16` واعتمادهما قبل البدء.

---

## `P17-01` — إضافة الترقيم (`Cursor Pagination`) والتصفية الزمنية في `GET /admin/v1/events`

- **المشكلة التي تحلها:** تعتمد نقطة `GET /admin/v1/events` في [handler.go](../../../internal/admin/handler.go) على `limit` و`status` فقط، مما يمنع تصفح الأحداث التاريخية بكفاءة عند نمو جدول `inbox_events`.
- **الهدف الذي تحققه:** دعم الترقيم القائم على المؤشر (`cursor` / `next_cursor`) والتصفية الزمنية (`from`، `to`) مع الحفاظ على التوافق الخلفي للاستدعاءات الحالية.
- **نطاق المهمة:** يشمل `internal/admin/handler.go`، واجهة `EventStore`، وتنفيذها في `internal/persistence/postgres/admin/admin_store.go`، مع تحديث اختبارات الإدارة ومواصفة OpenAPI.
- **خطوات التنفيذ:**
  1. توسيع استعلام `ListEvents` (أو إضافة معلمات اختيارية) لدعم `cursor` (مشفّر بـ `received_at, event_id`) ونطاق زمني `from`/`to` مع حد أقصى آمن للـ `limit`.
  2. إرجاع `next_cursor` في استجابة JSON عند وجود صفحات تالية، دون كسر الحقول الحالية (`events`).
  3. إضافة اختبارات تكامل ووحدة تغطي الترقيم المتعدد الصفحات والتصفية الزمنية ومنع BOLA.
- **الاعتماديات:** `P15` و`P16` (اكتمال جميع مهامهما واعتماد المرحلتين).
- **معايير القبول:**
  - [x] دعم `cursor` و`from`/`to` في `GET /admin/v1/events` مع الحفاظ على التوافق مع الاستدعاءات دون `cursor`.
  - [x] عدم تسرب أي بيانات لشركة خارج نطاق `company_id` المصرح به.
  - [x] نجاح اختبارات `internal/admin` و`internal/persistence/postgres`.
- **ملاحظة التنفيذ:** أُضيفت `EventQuery`/`EventPage` إلى [handler.go](../../../internal/admin/handler.go) مع مؤشر شفاف (`base64url` لـ `received_at,event_id`) ونطاق زمني `from` شامل و`to` حصري وحد `limit` آمن، وأُعيد `next_cursor` اختيارياً دون كسر حقل `events`. نُفّذت مفاتيح الاستعلام (keyset) في [admin_store.go](../../../internal/persistence/postgres/admin/admin_store.go) بجلب `limit+1` صفاً لمعرفة وجود صفحة تالية. حُدّثت [openapi-admin.yaml](../../api/openapi-admin.yaml) بالمعاملات والاستجابة الجديدة. الأدلة في [ARD-P17-01.md](../../ard/ARD-P17-01.md).
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P17-02`؛ لا تداخل مباشر في الملفات.

---

### `P17-02` — إضافة نقطة استعلام آمنة لحالة الحدث للأنظمة المتصلة (`Status Query API`)

- **المشكلة التي تحلها:** لا تستطيع الأنظمة المصدرية الاستعلام عن حالة حدث أرسلته مسبقاً عبر `cmd/api` (مثلاً عند انقطاع شبكة أو غياب webhook callback)، لأن عرض الحالة محصور حالياً في `cmd/admin`.
- **الهدف الذي تحققه:** توفير نقطة `GET /v1/inbound/{connector}/events/{event_id}` (أو بالـ `idempotency_key`) موقعة بـ HMAC للنظام المتصل نفسه ومحصّنة ضد BOLA.
- **نطاق المهمة:** يشمل `cmd/api/main.go`، `internal/ingestion/` (منفذ قراءة الحالة المحدود بالموصل والشركة)، والاختبارات المرتبطة.
- **خطوات التنفيذ:**
  1. تصميم التحقق الأمني للنقطة الجديدة باستخدام نفس آلية توقيع الموصل (`X-Webhook-Timestamp` + `X-Webhook-Signature` على المسار/الاستعلام) وحصر النتيجة بـ `source_system` المطابق للموصل المصادق عليه.
  2. إرجاع حالة الحدث الموحدة (`EventStatus`، `correlation_id`، `posted_entry_id` عند الترحيل) مع الالتزام الصارم بعدم كشف `ACCEPTED`/`SUBMITTED` على أنها `POSTED`.
  3. إضافة اختبارات أمنية وتكاملية في `cmd/api` تثبت منع وصول موصل إلى أحداث موصل آخر.
- **الاعتماديات:** `P15` و`P16` (اكتمال جميع مهامهما واعتماد المرحلتين).
- **معايير القبول:**
  - [x] توفر `GET /v1/inbound/{connector}/events/{event_id}` بتحقق HMAC صارم.
  - [x] عزل كامل لبيانات كل موصل/شركة (إرجاع `404` عند محاولة قراءة حدث لموصل آخر/نطاق آخر).
  - [x] نجاح `go test -race ./cmd/api ./internal/ingestion`.
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P17-01`؛ تسبق `P17-03` لتجنب تعارض تعديل `cmd/api/main.go`.
- **ملاحظة تنفيذ (2026-12-05):** أُضيفت نقطة `GET /v1/inbound/{connector}/events/{event_id}` في `cmd/api` مع تحقق HMAC ثابت الزمن مرتبط بالمسار والموصل ومعرّفات النطاق (`tenant_id`,`company_id`) والمهلة الزمنية، ودعم تدوير السر. يتطلب حل السر ربطاً نشطاً مطابقاً تماماً ومفتاحاً مربوطاً عبر `secret_ref` لذلك الموصل؛ لا يُقبل مفتاح البيئة العام عند غياب هذا الربط. تُخفى النطاقات غير المرتبطة بـ`404`. أُضيف منفذ قراءة محدود النطاق في `internal/ingestion` وتطبيق PostgreSQL في `internal/persistence/postgres/status_store.go`. لا يُعاد `posted_entry_id` إلا عندما تكون الحالة `POSTED` فعلياً. الأدلة في [ARD-P17-02.md](../../ard/ARD-P17-02.md).

---

### `P17-03` — إضافة طبقة حماية الحافة (`Rate Limiting`) على `cmd/api` و`cmd/admin`

- **المشكلة التي تحلها:** يفتقر `cmd/api` و`cmd/admin` إلى حد معدل طلبات (`Rate Limiting`) مدمج على مستوى التطبيق، مما يجعلهما عرضة لاستنزاف الموارد أو قاعدة البيانات في حال غياب أو تعطل بوابة API أمامهما.
- **الهدف الذي تحققه:** توفير middleware خفيف وقابل للضبط عبر متغيرات البيئة لتحديد معدل الطلبات (Token Bucket لكل مفتاح عميل/موصل/IP) مع إرجاع `429 Too Many Requests` وترويسة `Retry-After`.
- **نطاق المهمة:** يشمل `internal/server/` (middleware)، `internal/config/config.go` (إعدادات اختيارية مع قيمة افتراضية آمنة)، وربطه في `cmd/api/main.go` و`cmd/admin/main.go` مع استثناء نقاط الصحة (`/livez`, `/readyz`, `/startupz`).
- **خطوات التنفيذ:**
  1. تنفيذ `RateLimiter` middleware في `internal/server/` يدعم التنظيف الدوري للذاكرة وعدم تقييد نقاط الصحة.
  2. إضافة إعدادات الاختيارية في `internal/config/config.go` (مثل `HTTP_RATE_LIMIT_RPS` و`HTTP_RATE_LIMIT_BURST`).
  3. ربط الـ middleware في `cmd/api/main.go` و`cmd/admin/main.go`.
  4. كتابة اختبارات وحدة وتكامل للتحقق من إرجاع `429` عند تجاوز الحد، وعمل `/livez` و`/readyz` دون تقييد.
- **ملاحظة تنفيذ (2026-12-05):** أُضيفت طبقة `Token Bucket` في `internal/server/rate_limit.go` بمفاتيح IP/هوية/موصل، وتنظيف دوري، واستثناء نقاط الصحة، وربطها بخادمي API وAdmin عبر الإعدادات الافتراضية القابلة للضبط. دليل التنفيذ في [ARD-P17-03.md](../../ard/ARD-P17-03.md).
- **الاعتماديات:** `P15` و`P16` (ويُنفذ بعد `P17-01` و`P17-02` لتفادي تعارض تعديل `cmd/api/main.go`).
- **معايير القبول:**
  - [x] إرجاع `429 Too Many Requests` مع `Retry-After` عند تجاوز الحد المهيأ.
  - [x] بقاء نقاط الصحة `/livez`، `/readyz`، `/startupz` مستثناة من التقييد.
  - [x] نجاح `go test -race ./internal/server ./cmd/api ./cmd/admin`.
