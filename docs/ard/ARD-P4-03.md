# سجل القرار والتنفيذ — `P4-03`

- **المهمة:** `P4-03` — المطابقة ثلاثية الأطراف
- **المرحلة:** `P4`
- **تاريخ الإتمام:** 2026-12-02
- **الحالة عند الإغلاق:** منفذة
- **البيئة:** PostgreSQL محلي مع مخططات اختبار معزولة ومحرك `accountant_engine` عبر واجهته العامة.

## التنفيذ

- تنفذ `ReconciliationEngine` مطابقة ملخص المصدر المقدم مع أحداث التكامل المؤهلة حسب المستأجر والشركة والنظام والدفتر والفترة والعملة، ثم تقارن الإرسال المؤكد إلى المحرك.
- تصنف `MISSING`, `DUPLICATE`, `DELAYED`, `REJECTED`, و`VALUE_MISMATCH`، وتحفظ المجاميع وعدد السجلات وملخص المصدر وعناصر الفرق في `reconciliation_runs` و`reconciliation_items` بمعاملة واحدة.
- يستخرج `SDKGateway` المبلغ والعملة من القيد المنشور الذي أعاده المحرك أو snapshot حالة idempotency العامة، ثم يحفظهما في `engine_submissions`. بذلك يكون مبلغ طرف المحرك مستقلاً عن قيمة الحدث المعياري.
- لا تسمح التسوية إلا مع actor وسبب ومرجع إثبات، وتقيّد عملية التحديث بالمستأجر والشركة وبقاء العنصر مفتوحاً.

## أدلة القبول

| المعيار | الدليل | النتيجة |
| --- | --- | --- |
| الفئات الخمس | `TestReconcileClassifiesAllRequiredDiscrepancies` | جميع التصنيفات مطابقة |
| فرق محرك مستقل عن فرق التكامل | حالة `VALUE_MISMATCH` فيها مبلغ التكامل يساوي المصدر ومبلغ القيد المؤكد مختلف | مصنفة كفرق قيمة |
| مطابقة فعلية عبر PostgreSQL | `TestP4ReconciliationPersistsRunAndRequiresEvidenceToResolve` ينشر قيداً بمبلغ `13.75 SAR` | حُفظ وقُرئ مبلغ المحرك `13.75` من نتيجة القيد المؤكد |
| التسوية تتطلب actor وreason وevidence | الاختبار التكاملي نفسه | المدخل الناقص مرفوض؛ الشركة الأخرى محجوبة؛ الدليل الصحيح يحول العنصر إلى `RESOLVED` |

## الملفات والتنفيذ

- `internal/reconciliation/reconciliation.go` واختباراته.
- `internal/persistence/postgres/reconciliation_store.go`.
- `internal/engine/gateway/gateway.go` و`internal/persistence/postgres/ingestion/lifecycle_store.go` لتسجيل المبلغ المؤكد.
- `migrations/000003_p4_reliability_governance.up.sql`.

نجح `go test ./... -count=1` مع PostgreSQL ونجح `go build ./...`.

## الحدود

تأتي بيانات المصدر على شكل ملخص للفترة ضمن طلب الإدارة؛ لا ينشئ هذا التنفيذ تسويات أو قيوداً عكسية داخل قاعدة المحرك. نطاق المطابقة هو العملة والفترة المصرح بهما في الطلب.
