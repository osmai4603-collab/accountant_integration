# سجل القرار والتنفيذ - P3-02 اللياقة والأداء والتوثيق

- التاريخ: 2026-12-08
- المهمة: P3-02
- الحالة: منفذة ومتحققة للياقة والتوثيق؛ فحص PostgreSQL مسجل NOT_RUN حسب الخطة؛ معتمدة ضمن المرحلة P3
- النتائج المعمارية: ARCH-007، ARCH-008

## قواعد اللياقة

- أضيفت قاعدة في [architecture_boundaries_test.go](../../tests/contract/architecture_boundaries_test.go) تمنع استخدام `os.Getenv` و`os.LookupEnv` مباشرة في ملفات إنتاج تحت `cmd/*`.
- أضيف fixture يؤكد أن القاعدة تكتشف المخالفة.
- نُقل قراءة `INTEGRATION_DB_DSN` في أمر migration إلى [internal/config](../../internal/config/config.go).

## فحص ClaimNext

- غياب متغيرات DSN التالية: `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` و`TEST_DATABASE_URL` و`DATABASE_URL`.
- نتيجة الفحص: `NOT_RUN`.
- السبب الصريح: لا تتوفر قاعدة PostgreSQL اختبارية في جلسة التنفيذ، لذلك لم يُنفذ `EXPLAIN (ANALYZE, BUFFERS)` ولم يُفترض وجود Index Scan أو Seq Scan.
- لا يوصى بإضافة فهرس وفق هذه الخطة إلى أن تُتاح قاعدة مناسبة وتثبت النتيجة فعلياً بموافقة صريحة.

## التوثيق والهجرة

- نُقلت حالة المراجعة الحديثة إلى `CURRENT_PROJECT_STATUS.md`.
- تؤكد migration `000017_outbox_fencing_token` وجود up/down.
- أُغلقت نتائج ARCH-008 في المرجع المحدث؛ وتظل ARCH-007 مفتوحة للتحقق الحي فقط.
