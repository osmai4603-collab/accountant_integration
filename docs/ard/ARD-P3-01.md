# سجل القرار والتنفيذ - P3-01

- المهمة: P3-01
- المرحلة: P3
- التاريخ: 2026-12-06
- الحالة: منفذة

## النتيجة

عولجت التهيئة الصامتة للمدد الزمنية في `internal/config/config.go`. أصبحت جميع المدد التابعة للمتغيرات الحساسة تمر عبر `strictDurationOrDefault` ويُرجع `config.Load` خطأ واضحاً عند صيغة غير صالحة.

تشمل المتغيرات: `SHUTDOWN_GRACE_PERIOD` و`HTTP_READ_TIMEOUT` و`HTTP_READ_HEADER_TIMEOUT` و`HTTP_WRITE_TIMEOUT` و`HTTP_IDLE_TIMEOUT` و`DRAIN_DELAY` و`WORKER_POLL_INTERVAL` و`RETRY_BUDGET_WINDOW` و`CIRCUIT_BREAKER_COOLDOWN`.

## التغييرات

- استبدال القيم الصامتة المستندة إلى `durationOrDefault` بقيم افتراضية صريحة ثم تحقق صارم.
- إزالة دالة `durationOrDefault` غير المستخدمة.
- إضافة اختبارات لوحدات زمنية معطوبة لكل الحقول وإضافة حالات القيم السلبية والرموز الصفرية الموجودة سابقاً.

## أدلة القبول

- نجح `go test -race -count=1 ./internal/config/...`.
- نجحت القيم المعطوبة في إرجاع اسم المتغير في رسالة الخطأ.
- القيم في `deploy/k8s/configmap.yaml` و`deploy/compose/docker-compose.prod.yml` وملفات env صالحة بصيغة `time.ParseDuration`.
