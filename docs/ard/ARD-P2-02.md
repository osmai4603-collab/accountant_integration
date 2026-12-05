# سجل القرار والتنفيذ — `P2-02`

- **الحالة:** منفذة.
- **النتيجة:** أصبح حدث `commerce.sale.completed` بالإصدار `1.0` يتحول إلى `contracts.EconomicEvent` موحد، ثم يُفحص شكلياً وحسابياً دون أعداد عائمة أو تعديل المدخل.

## التنفيذ والقرارات

- سجل المحولات يفهرس كل محول بـ `(source_system, event_type, schema_version)` ويميّز غياب نوع الحدث عن إصدار غير مدعوم.
- محول البيع يحول الأموال عبر `contracts.NewMoney` و`shopspring/decimal` ويحافظ على هوية المصدر والأطراف والمستندات والأبعاد.
- المدقق يجمع مخالفات الحقول والعملات والدقة والحساب في تقرير RFC 9457 مع مؤشرات JSON Pointer. يفحص جمع البنود والخصم والضريبة والإجمالي دون تغيير `EconomicEvent` أو الحمولة.

## دليل القبول

- نجحت اختبارات `internal/normalization` و`internal/validation` ضمن `go test ./... -count=1`.
- تشمل الاختبارات نجاح التحويل، المحول الغائب، إصدار العقد غير المدعوم، عدم الاتزان، وتجميع عدة أخطاء والتحقق من عدم تغيير القيم المدخلة.
- لا يستخدم التنفيذ `float32` أو `float64` للحسابات المالية.

## الملفات الأساسية

- `internal/normalization/normalizer.go`
- `internal/normalization/normalizer_test.go`
- `internal/validation/validator.go`
- `internal/validation/validator_test.go`

## ملحق المرحلة التمهيدية الجديدة P2 — توحيد التمهيد

- أضيفت [prepare.go](../../internal/orchestration/prepare.go) كمساعد مشترك لـ `Normalize -> Validate -> SaveCanonicalEvent -> identity.Resolve -> router.Select`.
- يستدعيه المساران [processor.go](../../internal/orchestration/processor.go) و[ufis_processor.go](../../internal/orchestration/ufis_processor.go).
- حافظت الدالة المشتركة على رموز الفشل الخمسة المحددة في خطة المرحلة.
- نجح `go test -race -count=1 ./internal/orchestration/...`.
