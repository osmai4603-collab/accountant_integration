# سجل القرار والتنفيذ — `P4-04`

- **المهمة:** `P4-04` — التحكم الإداري والأمن والتدقيق
- **المرحلة:** `P4`
- **تاريخ الإتمام:** 2026-12-02
- **الحالة عند الإغلاق:** منفذة
- **الحد المعماري:** `cmd/admin` لا يستورد `sdk.Engine`؛ يستخدم قارئ حالة المحرك للقراءة فقط.

## التنفيذ

- يحقق middleware رموز JWT موقعة بـHS256 بوساطة سر خادمي لا يقل عن 32 بايت، ويتحقق من الانتهاء وهوية actor والمستأجر والشركات والأدوار.
- يطبق `READ_ONLY_AUDIT`, `REPLAY_OPERATOR`, و`CONFIG_ADMIN` مع فصل المهام، ويرفض جمع الأدوار المتعارضة، ويطبق حراسة company/tenant في الاستعلام والإعادة والتسوية.
- فعّل واجهات عرض الأحداث وReplay والمطابقة وتسوية الفروقات. يتطلب Replay سبباً، وتتطلب التسوية سبباً ومرجع إثبات.
- يسجل `AuditStore` الأفعال قبل تنفيذها، ويضيف سلسلة hash لكل مستأجر تحت advisory lock. تمنع قاعدة البيانات `UPDATE/DELETE` على `audit_records`.
- تفشل واجهات التحكم مغلقة إذا تعذر تسجيل المحاولة أو الإجراء؛ لا يتم استدعاء replay أو القراءة أو التسوية عند تعطل مخزن التدقيق.
- تنقي طبقة `slog` الرسائل والحقول من bearer tokens والأسرار والبريد والأرقام الحساسة ومحارف CR/LF، ولا تعيد واجهات الإدارة الحمولة الخام.

## أدلة القبول

| المعيار | الدليل | النتيجة |
| --- | --- | --- |
| رفض viewer لمحاولة replay | `TestReadOnlyAuditCannotReplayAndDeniedAttemptIsAudited` | `403` بلا استدعاء Replay مع سجل رفض |
| عزل الشركة ومنع BOLA | `TestCompanyScopeBlocksCrossCompanyEventListing` و`TestTenantGuardPreventsCrossTenantAndCrossCompanyAccess` | `403` دون استعلام بيانات الشركة الأخرى |
| سجل العرض الإداري | `TestEventListingIsTenantScopedAndAudited` | القراءة مقيدة ومسجلة |
| تسجيل replay والمطابقة والتسوية قبل التنفيذ | `TestAuthorizedReplayIsAuditedBeforeItRuns` و`TestReconciliationRunAndResolutionAreAudited` | لكل إجراء سجل سابق في المخزن قبل استدعاء الخدمة |
| مخزن التدقيق متطلب إلزامي | `TestAdminFailsClosedWhenDeniedActionCannotBeAudited` | أعاد `503` ولم ينفذ replay عند تعطل المخزن |
| رفض تسوية بلا دليل | `TestResolutionRequiresReasonAndEvidence` | `400` دون تنفيذ أو تسجيل تسوية |
| سلسلة audit append-only | `TestP4AuditStoreIsAppendOnlyAndMaintainsTenantHashChain` | hash السابق مرتبط؛ update/delete مرفوضان من PostgreSQL |
| SoD والتحقق من الرمز | اختبارات `internal/security` | الأدوار المتعارضة والرمز المنتهي مرفوضان |
| تنقية السجلات | `TestLogRedactorMasksSensitiveValuesAndLineBreaks` و`TestRedactingHandlerSanitizesMessagesAttributesAndErrors` | الأسرار وPII ومحارف حقن السجلات غير موجودة في المخرجات |

## الملفات والتنفيذ

- `internal/security/*`, `internal/admin/*`, `cmd/admin/main.go`.
- `internal/persistence/postgres/audit_store.go`, `internal/persistence/postgres/admin/admin_store.go`.
- `internal/observability/redacting_handler.go` وتهيئة `internal/observability/logger.go`.
- هجرة P4 تضيف حقول التدقيق وتمنع تعديل السجلات.

نجح `go test ./... -count=1` مع PostgreSQL ونجح `go build ./...`.

## متطلبات النشر

يجب توفير `ADMIN_TOKEN_HMAC_SECRET` وتوقيع الرموز من جهة موثوقة تضبط claims الموثقة. لا تُنشأ مفاتيح تشغيل أو حسابات مستخدمين ضمن هذا التنفيذ.
