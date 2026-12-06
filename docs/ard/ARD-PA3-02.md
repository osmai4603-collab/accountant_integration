# سجل القرار والتنفيذ — `P3-02`

- **الحالة:** منفذة.
- **النطاق:** تفكيك حزمة `internal/persistence/postgres` إلى حزم فرعية متماسكة دون تغيير SQL أو واجهات المجال.

## التنفيذ والقرارات

- فُصلت مخازن PostgreSQL إلى حزم مجال:
  - `postgres/schema`: فحص المخطط والمهاجر.
  - `postgres/ingestion`: Inbox وOutbox وDLQ ودورة الحياة.
  - `postgres/orchestration`: المطابقة والمشتقات والقواعد ونشر المجموعات والتسوية وأحداث التدقيق.
  - `postgres/ufis`: مخازن الإدارة والإصدارات الخاصة بـ UFIS.
  - `postgres/admin`: مخازن الإدارة وReplay وStatus.
  - `postgres/reliability`: مقاييس التشغيل.
  - `postgres/connectors`: مخازن الموصلات والـ OAuth وفحص الموصلات.
  - `postgres/testutil`: بيئة PostgreSQL المعزولة للاختبارات.
- حُدثت نقاط التركيب والاستيرادات في `cmd/*` و`tests/testsupport` وملفات الاختبارات التكاملية.
- أزيلت الاعتمادات القديمة على حزمة الجذر؛ لا تحتوي حزمة الجذر على ملفات Go إنتاجية.

## دليل القبول

| الحزمة | الاعتمادات الداخلية المباشرة |
|---|---:|
| `postgres/admin` | 7 |
| `postgres/connectors` | 2 |
| `postgres/ingestion` | 5 |
| `postgres/orchestration` | 9 |
| `postgres/reliability` | 1 |
| `postgres/schema` | 0 |
| `postgres/testutil` | 0 |
| `postgres/ufis` | 1 |

- السقف السابق `Ce=14`; السقف الجديد `Ce=9`.
- نجح `go list ./...` ولا توجد دورات اعتمادية في الحزم الجديدة.
- نجح `go build ./...`.
- نجح `go vet ./...`.
- نجحت اختبارات حزم `internal/persistence/postgres/...` ونقاط التركيب المختارة.
