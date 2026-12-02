# سجل القرار والتنفيذ — `P2-04`

- **الحالة:** منفذة.
- **النتيجة:** العامل يطالب بحدث قابل للمعالجة عبر `FOR UPDATE SKIP LOCKED`، ويحمي الانتقالات بمهلة وإشارة fencing وإصدار CAS، ثم يحدّث الحالة إلى `POSTED` فقط بعد تأكيد المحرك.

## التنفيذ والقرارات

- `LifecycleStore` يطبق تسلسل convoy على `ordering_key` ويمنح lease و`fencing_token` ويرفض تحديثات version أو token القديمة.
- `Processor` ينسق التطبيع والتحقق والهوية والتوجيه والربط، ويسجل نتيجة المحرك. النتيجة الملتبسة تتحول إلى `RECONCILIATION_REQUIRED`، ولا يعاد إرسال حدث `SUBMITTED` عميانياً عند استعادته.
- `cmd/worker` يهيئ قاعدة التكامل وPostgreSQL الخاص بالمحرك وSDK و`SDKGateway`، وينفذ دفعات محدودة مع جاهزية وتنظيف عكسي للموارد.
- دُمج تعديل العامل المتزامن الذي أكده المستخدم مع `P2-04`: خانة batch واحدة تمنع تراكم goroutines، وتعالج إشارة الإيقاف بأولوية، وتنتظر الأعمال القائمة ضمن مهلة الإغلاق.
- كشف اختبار التشغيل أن محرك `accountant_engine` كان يمرر `NULL` بدلاً من JSON snapshot غير فارغ إلى عمود `entry_snapshot NOT NULL`. أُصلح موقع تمرير القيمة واختبار الانحدار في الاعتماد المحلي الشقيق: [events.go](../../accountant_engine/storage/postgres/events.go) و[coverage_p2_postgres_test.go](../../accountant_engine/storage/postgres/coverage_p2_postgres_test.go). هذا التعديل موجود في مستودع `accountant_engine` المنفصل عن مستودع التكامل.

## دليل القبول

- نجحت اختبارات `Processor` لمسار الترحيل المؤكد، وفشل التحقق، ورفض ربط الهوية، والنتيجة الملتبسة، واستعادة حالة `SUBMITTED`.
- نجحت اختبارات PostgreSQL التي تثبت Sequential Convoy ورفض fencing token وإصدار CAS القديمين.
- نجح اختبار `TestP2VerticalSlicePostsSignedSaleThroughSDK`: أرسل طلباً موقعاً إلى معالج API، وحفظه، ثم عالجه `Processor` مع SDK الحقيقي. كانت الحالة النهائية `POSTED`، وسُجل `engine_entry_id` موجوداً وحالته `posted` في قاعدة المحرك، مع سطرين ومجموع مدين `10000` ومجموع دائن `10000` بوحدات SAR الصغرى.
- اجتاز `go build ./...` و`go test ./... -count=1` مع PostgreSQL، كما اجتاز اختبار الانحدار المقابل في `accountant_engine/storage/postgres`.

## الملفات الأساسية

- `internal/orchestration/processor.go`
- `internal/persistence/postgres/lifecycle_store.go`
- `internal/persistence/postgres/p2_postgres_integration_test.go`
- `cmd/worker/main.go`
- `cmd/api/p2_e2e_integration_test.go`
