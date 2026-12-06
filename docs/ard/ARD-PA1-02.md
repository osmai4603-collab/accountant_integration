# `ARD-PA1-02` — تمرير Principal في تعويضات UFIS

- **التاريخ:** 2026-12-07
- **الحالة:** منفذة ومتحققة
- **المهمة:** `P1-02`
- **المرحلة:** `P1`
- **النتائج المعمارية:** `ARCH-002`

## ملخص التنفيذ

أصبح عقد التعويض العكسى يحمل هوية الفاعل والمستأجر والشركة:

- أضيف `ReverseCommand` إلى `ReversalGateway` ويشمل `CompanyID` و`EntryID` و`Reason` و`ActorID` و`TenantID`.
- يمرر `UFISProcessor.compensateSet` TenantID من الـ envelope ومعرّف Actor من أمر العضو أو الهوية الافتراضية الموثقة.
- يرفق `SDKGateway.ReverseEntry` `publicapplication.Principal` قبل استدعاء ReverseEntry وGetEntry.
- يرفض بوابة العكس الطلبات التي تفتقد هوية المستأجر أو الفاعل أو الشركة أو سبب التعويض.

## الأدلة والتحقق

- نجح الاختبار الضيق: `go test -race -count=1 ./cmd/worker ./internal/config ./internal/engine/... ./internal/orchestration ./tests/contract`.
- `gateway_test.go` يتحقق من وصول ActorID وTenantID وCompanyIDs إلى سياق ReverseEntry.
- `engine_gateway_contract_test.go` يتحقق من نفس Principal عبر عقد Contract للبوابة.
- `ufis_posting.go` يستدعي `ReversalGateway.ReverseEntry` بـ `ReverseCommand` كامل الهوية.

## حدود التحقق

لم يُشغل عقد محرك حقيقي خارجي؛ الاختبارات تستخدم Ledger وسجلًا فعليًا للسياق. البوابة المعتمدة تغطي الكود والحزم المدرجة في الخطة.
