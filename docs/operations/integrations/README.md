# سجلات تأهيل التكاملات الخارجية (`docs/operations/integrations/`)

- **الحالة:** نشط
- **المالك:** Integration / Operations Owner
- **آخر مراجعة:** 2026-12-06
- **المصدر المعتمد (Canonical Source):** ./README.md
- **المرجع الحاكم:** [../INTEGRATION_PLATFORM_PRODUCTION_READINESS.md](../INTEGRATION_PLATFORM_PRODUCTION_READINESS.md)

## الغرض

يحتوي هذا المجلد على سجلات التأهيل والاعتماد المستقلة لكل نظام خارجي وموصل وقطاع قبل السماح له بإرسال معاملات محاسبية حقيقية في بيئة الإنتاج.

## القاعدة التشغيلية
>
> **لا يُفعّل أي نظام متصل (`Connected System`) في بيئة الإنتاج قبل وجود سجل تأهيل خاص به هنا بحالة `APPROVED` واستيفاء بوابات التأهيل (`Gate A`–`Gate G`).**

## خطوات إضافة تكامل خارجي جديد

1. انسخ [`_template.yaml`](./_template.yaml) إلى `<integration-id>.yaml` داخل هذا المجلد.
2. حدد النطاق (`tenant_id`، `company_id`، `allowed_ledger_ids`) وأحداث القطاع المستهدفة.
3. نفّذ بوابات التأهيل السبع (`Gate A` إلى `Gate G`) الموثقة في [وثيقة الجاهزية](../INTEGRATION_PLATFORM_PRODUCTION_READINESS.md)، وسجّل حالة الاختبارات في قسم `verification`.
4. استوفِ موافقات المالكين في قسم `approval` قبل تغيير الحالة إلى `PILOT` ثم `APPROVED`.

> [!CAUTION]
> يُمنع وضع أي أسرار أو مفاتيح توقيع أو رموز وصول حقيقية داخل ملفات YAML في هذا المجلد؛ يُكتفى بذكر اسم المرجع في مدير الأسرار (`secret_reference`).
