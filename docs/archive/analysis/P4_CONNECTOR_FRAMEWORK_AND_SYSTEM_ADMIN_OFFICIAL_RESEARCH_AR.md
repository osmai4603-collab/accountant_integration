# بحث مرجعي من المصادر الرسمية الموثوقة — الأولوية (4): منظومة الموصلات وإدارة `connected_systems` (`Connector Framework & System Lifecycle`)

> [!NOTE]
> **وثيقة بحث مؤرشفة (منتهية):** هذا البحث التمهيدي أُنجز واستُخدم كمرجع لمرحلة التنفيذ المقابلة. الخطة المنفذة: [../../archive/plans/P12-connector-framework-system-admin.md](../plans/P12-connector-framework-and-system-admin.md)، ودليل الإغلاق: [../../ard/P12-completion-report.md](../../ard/P12-completion-report.md). للحالة الحالية المعتمدة راجع [../../CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md).

- **تاريخ الإعداد:** 2026-12-03
- **الأولوية المستهدفة:** الأولوية رقم (4) في [POST_P8_EVALUATION_REVIEW_AR.md](./POST_P8_EVALUATION_REVIEW_AR.md)
- **الملفات المعنية في المشروع:**
  - [internal/connectors/webhook.go](../../../internal/connectors/webhook.go)
  - [internal/admin/](../../../internal/admin/) و[cmd/admin/main.go](../../../cmd/admin/main.go)
  - جدول `connected_systems` في [migrations/000001_init_integration_core.up.sql](../../../migrations/000001_init_integration_core.up.sql)
- **امتداد مرجعي في المشروع:** يبني على [SOURCE_CONNECTORS_OFFICIAL_RESEARCH_AR.md](../../analysis/SOURCE_CONNECTORS_OFFICIAL_RESEARCH_AR.md) ويركز على الفجوة التنفيذية الحالية (Pull / Batch / OAuth2 / Admin Lifecycle).

---

## 1. الخلاصة التنفيذية

لا يزال المكون الخارجي للموصلات في [internal/connectors/webhook.go](../../../internal/connectors/webhook.go) يقتصر على استقبال `Webhook` موقع بـ `HMAC-SHA256`. كما أن `P7` أضافت واجهات إدارة `UFIS Rules/Mappings` في `cmd/admin`، لكنها لم تضف واجهات إدارة `connected_systems` (تسجيل الأنظمة القطاعية، ربطها بالمستأجر والشركة والدفاتر المسموحة، تدوير الأسرار، إيقاف الاتصال، ومراقبة صحته).

---

## 2. التأصيل من المصادر الرسمية الموثوقة

### 2.1 بروتوكول الموصلات القياسي (`Airbyte Protocol Specification`)

يحدد **Airbyte Protocol** أربع عمليات قياسية تفصل بروتوكول المصدر عن قلب المنصة:

1. **`SPEC`:** وصف مخطط التهيئة المطلوب للموصل (بيانات الاعتماد، النطاق، الفاصل الزمني).
2. **`CHECK`:** فحص جاهزية الاتصال وصحة بيانات الاعتماد والصلاحيات قبل بدء المزامنة أو التفعيل.
3. **`DISCOVER`:** استكشاف الجداول/التدفقات المتاحة في النظام الخارجي.
4. **`READ` مع رسائل `STATE`:** سحب البيانات تزايدياً (`Incremental Sync`) مع حفظ مؤشر التقدم (`Cursor / Checkpoint`) بعد كل دفعة بحيث يستأنف النظام من آخر نقطة آمنة عند الانقطاع دون تكرار أو فقدان.

### 2.2 أنماط التكامل المؤسسي (`Enterprise Integration Patterns — EIP`)

- **Event-Driven Consumer:** لاستقبال `Webhooks` الفورية (موجود جزئياً).
- **Polling Consumer:** لمحركات السحب المجدول (`API Pull`) التي تستدعي APIs الأنظمة الخارجية (`POS / ERP`) مع احترام حدود المعدل (`Rate Limiting` و`Retry-After` وفق `RFC 9110`).
- **Batch File Adapter:** لاستيراد الملفات الدفعية (`CSV / JSONL / Parquet`) مع التحقق من التجزئة (`Checksum`) وتسجيل دفعة الاستيراد لضمان عدم تكرار الملف.

### 2.3 المصادقة مع الأنظمة الخارجية (`IETF RFC 6749` و`RFC 9700`)

- **OAuth 2.0 Client Credentials Grant (`RFC 6749 §4.4`):** للتكامل الخادمي (`Machine-to-Machine`) حيث يطلب الموصل `access_token` قصير العمر باستخدام `client_id` و`client_secret`.
- **OAuth 2.0 Security Best Current Practice (`IETF RFC 9700`):**
  - إلزام **تدوير رموز التحديث (`Refresh Token Rotation`)** عند استخدام `Refresh Token Grant` وإبطال الرمز القديم فور استخدامه.
  - منع حفظ الأسرار كنص صريح؛ تشفير أسرار الاعتماد (`Envelope Encryption`) وحجبها في السجلات وواجهات العرض.

### 2.4 إدارة دورة حياة الأسرار وتدويرها (`NIST SP 800-57 Part 1 Rev. 5` و`Standard Webhooks`)

- يوصي **NIST SP 800-57** بتحديد **فترة صلاحية (`Cryptoperiod`)** لمفاتيح التوقيع ودعم **فترة تداخل مزدوجة (`Dual-Key / Grace Window`)** أثناء التدوير بحيث يقبل النظام التوقيع بالمفتاح القديم والجديد مؤقتاً قبل سحب القديم، لمنع انقطاع الأنظمة القطاعية الحية أثناء التدوير.

---

## 3. التصميم المقترح لإغلاق الفجوة

1. **توسيع `internal/connectors/`:**
   - تعريف واجهة موحدة للموصلات (`Connector`: `Check(ctx)`, `Pull(ctx, cursor)`, `Supports()`) بجانب مسار `Webhook` الحالي.
   - إضافة وحدة `OAuth2TokenManager` تدعم `Client Credentials` و`Refresh Token` مع تخزين آمن وتجديد تلقائي.
   - إضافة مجدول سحب (`Pull Scheduler`) ومستورد دفعي (`Batch Importer`) يسلمان الأحداث الخام إلى `internal/ingestion` عبر نفس منفذ الاستيعاب لضمان `Inbox` و`Idempotency`.
2. **واجهات `connected_systems` في `cmd/admin` (`RBAC + SoD + Audit`):**
   - `POST /admin/v1/connectors/systems`: تسجيل نظام متصل وربطه بـ `(tenant_id, company_id, allowed_ledger_ids)`.
   - `POST /admin/v1/connectors/systems/{id}/check`: تشغيل فحص الجاهزية (`CHECK`).
   - `POST /admin/v1/connectors/systems/{id}/rotate-secret`: تدوير سر `HMAC` مع نافذة تداخل (`Grace Period`).
   - `POST /admin/v1/connectors/systems/{id}/suspend` و`activate`: إيقاف أو تفعيل الاتصال مع سجل تدقيق غير قابل للتعديل.

---

## 4. المراجع الرسمية المعتمدة

1. **Airbyte Protocol Specification** — *`SPEC`, `CHECK`, `DISCOVER`, `READ`, and `STATE` Checkpointing*.
2. **IETF RFC 6749** — *The OAuth 2.0 Authorization Framework* & **IETF RFC 9700** — *Best Current Practice for OAuth 2.0 Security*.
3. **NIST SP 800-57 Part 1 Rev. 5** — *Recommendation for Key Management (Cryptoperiod & Key Rotation)*.
4. **Enterprise Integration Patterns** — *Polling Consumer & File Transfer / Batch Adapter*.
5. **Standard Webhooks Specification** — *Dual-Secret Verification During Key Rotation*.
