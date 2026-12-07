# Testing & QA Audit Checklist

استخدم Pass / Fail / Partial / Not Applicable / Not Assessed مع دليل لكل بند.

## Strategy and traceability
- [ ] توجد استراتيجية اختبار مرتبطة بمخاطر المنتج.
- [ ] المتطلبات/معايير القبول مرتبطة باختبارات.
- [ ] المكونات الحرجة لها مستويات اختبار مناسبة.
- [ ] توجد استراتيجية regression واضحة.

## Test quality
- [ ] لكل اختبار هدف سلوكي واضح.
- [ ] Assertions تتحقق من النتيجة والآثار المهمة.
- [ ] الاختبار يفشل عند كسر السلوك المستهدف.
- [ ] لا توجد اختبارات فارغة أو assertions ضعيفة أو skipped بلا مبرر.
- [ ] أسماء الاختبارات ورسائل الفشل تشخيصية.

## Scenario coverage
- [ ] Happy path.
- [ ] Negative/invalid input.
- [ ] Boundary and edge cases.
- [ ] Dependency failure and timeout.
- [ ] Retry, duplicate request, idempotency.
- [ ] Partial failure and rollback.
- [ ] Concurrency/race conditions.
- [ ] Authorization roles where relevant.
- [ ] Migration and compatibility where relevant.

## Isolation and reliability
- [ ] الاختبارات مستقلة عن ترتيب التشغيل.
- [ ] لا تعتمد على حالة مشتركة غير مضبوطة.
- [ ] تنظيف الموارد والبيانات.
- [ ] التحكم بالوقت والعشوائية عند الحاجة.
- [ ] لا توجد sleeps أو network dependencies هشة.
- [ ] Flaky tests محددة ومحللة.

## Test doubles
- [ ] Mocks لا تخفي تكاملات مهمة.
- [ ] Test doubles تمثل العقود الواقعية.
- [ ] لا يجري mock للمنطق الذي يفترض اختباره.
- [ ] توجد اختبارات تكامل/عقد للحدود المهمة.

## Coverage and mutation
- [ ] أداة التغطية ونطاقها معروفان.
- [ ] line/branch/function coverage موضحة منفصلة.
- [ ] الاستثناءات موثقة.
- [ ] المكونات الحرجة لا تختبئ خلف متوسط عام.
- [ ] mutation testing مستخدم أو مبرر عدم استخدامه.

## CI and execution
- [ ] الاختبارات تنفذ في CI.
- [ ] الفشل يمنع الدمج/الإصدار حسب مستوى الخطورة.
- [ ] الاختبارات قابلة لإعادة التشغيل محلياً.
- [ ] بيئة الاختبار منفصلة عن الإنتاج.
- [ ] نتائج الاختبارات وتقاريرها محفوظة.
