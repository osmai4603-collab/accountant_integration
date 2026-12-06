# تفاصيل المرحلة `P9` — إغلاق الثغرات الأمنية المباشرة (`LedgerID` BOLA و`Outbox SSRF`)

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **الحالة:** معتمدة؛ اكتملت `P9-01` و`P9-02` بتاريخ 2026-12-04.
- **تقرير الإغلاق:** [P9-completion-report.md](../../ard/P9-completion-report.md)
- **المرجع البحثي:** [P1_SECURITY_HARDENING_LEDGER_SSRF_OFFICIAL_RESEARCH_AR.md](../analysis/P1_SECURITY_HARDENING_LEDGER_SSRF_OFFICIAL_RESEARCH_AR.md)
- **هدف المرحلة:** إغلاق ثغرتي التفويض على مستوى الدفتر (`BOLA`) وتزوير الطلب من جانب الخادم (`SSRF` / `DNS Rebinding`) قبل فتح المنصة لأنظمة خارجية جديدة.
- **الاعتماد على المرحلة السابقة:** اكتمال واعتماد `P8` ([P8-completion-report.md](../../ard/P8-completion-report.md)).

---

## `P9-01` — تقييد تفويض الدفتر المحاسبي (`LedgerID`) في `connected_systems` و`Identity Resolver`

- **حالة المهمة:** منفذة ومتحقق منها.

1. **المشكلة التي تحلها:** يسند [internal/identity/resolver.go](../../../internal/identity/resolver.go) قيمة `ledgerID` الواردة في الحدث مباشرة إلى `TenantContext`، بينما لا يتحقق استعلام `ActiveBinding` في [internal/persistence/postgres/orchestration/mapping_store.go](../../../internal/persistence/postgres/orchestration/mapping_store.go) من أن الدفتر مصرح به لهذا الاتصال في `connected_systems`.
2. **الهدف الذي تحققه:** فرض مبدأ أقل صلاحية (`NIST AC-6`) ومنع `BOLA` (`OWASP API1:2023`) بحيث يرفض النظام (`Fail-Closed`) أي حدث يطلب دفتراً غير مرتبط صراحةً بالاتصال الخارجي.
3. **نطاق المهمة:**
   - *داخل النطاق:* `migrations/*` (هجرة آمنة ذهاباً وإياباً)، `internal/identity/*`، `internal/persistence/postgres/orchestration/mapping_store.go`، واختبارات الوحدة والتكامل.
   - *خارج النطاق:* تعديل منطق `accountant_engine` أو واجهات `cmd/admin` (المؤجلة لـ `P12`).
4. **خطوات التنفيذ:**
   1. إنشاء هجرة SQL (`000008_p9_connected_system_ledgers`) تضيف آلية تقييد الدفاتر المسموحة لجدول `connected_systems` (مثل عمود `allowed_ledger_ids TEXT[] NOT NULL DEFAULT '{}'` أو جدول ربط `connected_system_ledgers` مع `default_ledger_id`).
   2. تحديث استعلام `ActiveBinding` في [mapping_store.go](../../../internal/persistence/postgres/orchestration/mapping_store.go) لإرجاع الدفاتر المسموحة أو التحقق منها، وتحديث [resolver.go](../../../internal/identity/resolver.go) بحيث:
      - إذا كان `ledgerID` فارغاً وكان للاتصال دفتر افتراضي وحيد، يُستخدم الدفتر الافتراضي المصرح به (أو يُرفض إذا لم يُحدد).
      - إذا مرّر الحدث `ledgerID` غير موجود ضمن الدفاتر المسموحة للاتصال، يُرجع `ErrUnauthorizedSourceBinding` فوراً.
   3. كتابة اختبارات وحدة في `internal/identity/resolver_test.go` واختبارات تكامل سلبية في `tests/integration/` تثبت رفض حدث يحمل `ledger_id` غير مصرح به للاتصال حتى لو كان تابعاً لنفس `tenant_id` و`company_id`.
5. **الاعتماديات:** `P8` (معتمدة).
6. **معايير القبول:**
   - [x] نجاح الهجرة `up` و`down` على PostgreSQL دون كسر بيانات `P1`–`P8`.
   - [x] رفض أي حدث يستخدم `ledger_id` غير مصرح به لـ `connected_systems` بخطأ `ErrUnauthorizedSourceBinding`.
   - [x] نجاح `go test -race ./internal/identity/... ./internal/persistence/postgres/...`.

---

## `P9-02` — تحصين `Outbox SigningPublisher` ضد `SSRF` و`DNS Rebinding`

- **حالة المهمة:** منفذة ومتحقق منها.

1. **المشكلة التي تحلها:** يقبل `SigningPublisher.Publish` في [internal/reliability/outbox.go](../../../internal/reliability/outbox.go) عناوين `http` و`https` دون حظر عناوين IP الداخلية/المحلية/Metadata ودون فحص IP الفعلي لحظة الاتصال (`TOCTOU / DNS Rebinding`).
2. **الهدف الذي تحققه:** حماية طبقة تسليم `Transactional Outbox` من هجمات `SSRF` وفق `OWASP SSRF Prevention Cheat Sheet` وباستخدام `net.Dialer.Control` القياسي في Go.
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/reliability/outbox.go`، `internal/config/` (خيارات الإنتاج والـ Allowlist)، `cmd/worker/main.go`، و`internal/reliability/outbox_test.go`.
   - *خارج النطاق:* تغيير جدول `outbox_messages` أو آلية توقيع `HMAC`.
4. **خطوات التنفيذ:**
   1. إضافة سياسة وجهة قابلة للتهيئة في `SigningPublisher` تشمل:
      - إلزام `https` في البيئات غير التطويرية (`RequireHTTPS` / `APP_ENV != development,test`).
      - دعم `AllowedHosts` / `Allowlist` اختيارية (أو إلزامية في الإنتاج) للنطاقات المعتمدة.
   2. بناء `http.Transport` مخصص يعتمد `net.Dialer.Control` لفحص عنوان IP المحسوم فعلياً قبل مصافحة TCP وحظر جميع النطاقات غير العامة:
      - `Loopback` (`127.0.0.0/8`, `::1/128`)
      - `Private` (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`)
      - `Link-Local & Cloud Metadata` (`169.254.0.0/16`, `fe80::/10`)
      - `Unspecified / Multicast / CGNAT` (`0.0.0.0/8`, `100.64.0.0/10`).
   3. الإبقاء على `CheckRedirect` المانع لإعادة التوجيه (`http.ErrUseLastResponse`) وضبط `DialContext` بحيث لا يتجاوز هذه الحماية.
   4. كتابة اختبارات وحدة في `outbox_test.go` تغطي حظر `127.0.0.1`، `169.254.169.254`، `10.0.0.1`، `[::1]`، ورفض `http://` عند تفعيل وضع الإنتاج.
5. **الاعتماديات:** لا توجد اعتمادية على `P9-01` (يمكن تنفيذها بالتوازي).
6. **معايير القبول:**
   - [x] رفض جميع عناوين IP الخاصة والمحلية وMetadata لحظة الاتصال عبر `net.Dialer.Control`.
   - [x] رفض `http://` غير المشفر في وضع الإنتاج، وإبقاء تعطيل إعادة التوجيه.
   - [x] نجاح `go test -race ./internal/reliability/...` و`go build ./...`.
