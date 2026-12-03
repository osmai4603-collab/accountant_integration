# ARD-P8-01 — اختبارات التكامل الحتمية لسيناريوهات UFIS

- **الحالة:** منفذة
- **التاريخ:** 2026-12-03
- **النطاق:** اختبارات تكامل PostgreSQL و`accountant_engine` لـ `0/N` وإعادة التشغيل والثبات التاريخي.

## المخرجات

- أضيفت حزمة [اختبار P8 الحية](../../tests/integration/ufis_verification_test.go).
- أُضيفت migrations P7 إلى تهيئة PostgreSQL الاختبارية حتى `000007`.
- تغطي الحالة الحية:
  - اشتقاق `0` وحفظ `DerivationDecision` وانتقال الأب إلى `NO_FINANCIAL_IMPACT`.
  - اشتقاق `1` وترحيل قيد محاسبي واحد بنجاح.
  - اشتقاق `N` وترحيل الأعضاء الناجحة، مع فشل عمداً في عضو مستقل والتحقق من حالة `PARTIALLY_POSTED`.
  - replay جزئي والتحقق من عدم تكرار الأعضاء الناجحة.
  - اشتقاق خمسة أحداث مستقلة وترحيلها عبر حزمة posting live إلى المحرك الفعلي.
  - عدم تكرار الاشتقاق أو posting set عند replay.
  - ثبات `KnowledgeReleaseID` عند إدخال إصدار تاريخي جديد.

## التحقق

تم تشغيل الاختبارات الحية المعزولة بمخططات PostgreSQL مؤقتة مع:

`INTEGRATION_DB_DSN='postgres:///postgres?host=/var/run/postgresql' ENGINE_DB_DSN='postgres:///postgres?host=/var/run/postgresql'`

النتيجة: نجحت اختبارات P8 الحية واختبارات PostgreSQL الحية.

## ملاحظة التوازي

يتسلسل P8-01 قبل P8-02؛ اختبارات الانحدار والتوثيق تُنفذ بعدها.
