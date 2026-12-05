# ملخص التغيير
<!-- اشرح التغيير وسببه باختصار -->

## نوع التغيير

- [ ] إصلاح أو تحسين داخل المنصة الأساسية
- [ ] إضافة/تعديل نوع حدث أو Schema (`internal/normalization`, `internal/contracts`)
- [ ] إضافة/تعديل موصل خارجي (`internal/connectors`)
- [ ] تعديل قواعد UFIS أو Mapping أو Routing (`internal/rules`, `internal/mapping`, `internal/routing`)
- [ ] تعديل عقود API (`docs/api/openapi-*.yaml`)

## قائمة التحقق الأساسية

- [ ] نجح `gofmt` و`go vet ./...` و`go build ./...`
- [ ] نجح `go test -race -count=1 ./...`
- [ ] حُدّثت الوثائق ذات الصلة (إن وجدت) بروابط نسبية

## بوابة تأهيل التكاملات الخارجية (عند انطباقها)
>
> المرجع: `docs/operations/INTEGRATION_PLATFORM_PRODUCTION_READINESS.md`

- [ ] **موصل أو حدث جديد:** تم تحديث/إنشاء سجل التأهيل في `docs/operations/integrations/<integration-id>.yaml` وإرفاق اختبارات العقد و`Idempotency`
- [ ] **قواعد UFIS / Mapping / FX:** تم التحقق من التوازن المحاسبي ومراجعة `Accounting Owner`
- [ ] **عقد OpenAPI:** تم التحقق من تطابق المسارات والـ Schemas مع التنفيذ
- [ ] لا ينطبق (تغيير داخلي لا يضيف تكاملاً أو حدثاً أو قاعدة محاسبية)
