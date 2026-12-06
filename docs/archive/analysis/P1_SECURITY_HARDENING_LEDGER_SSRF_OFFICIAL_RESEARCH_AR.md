# بحث مرجعي من المصادر الرسمية الموثوقة — الأولوية (1): إغلاق الثغرات الأمنية المباشرة (`LedgerID` BOLA و`Outbox SSRF`)

> [!NOTE]
> **وثيقة بحث مؤرشفة (منتهية):** هذا البحث التمهيدي أُنجز واستُخدم كمرجع لمرحلة التنفيذ المقابلة. الخطة المنفذة: [../../archive/plans/P9-security-hardening-ledger-and-ssrf.md](../../archive/plans/P9-security-hardening-ledger-and-ssrf.md)، ودليل الإغلاق: [../../ard/P9-completion-report.md](../../ard/P9-completion-report.md). للحالة الحالية المعتمدة راجع [../../CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md).

- **تاريخ الإعداد:** 2026-12-03
- **الأولوية المستهدفة:** الأولوية رقم (1) في [POST_P8_EVALUATION_REVIEW_AR.md](./POST_P8_EVALUATION_REVIEW_AR.md)
- **الملفات المعنية في المشروع:**
  - [internal/identity/resolver.go](../../../internal/identity/resolver.go)
  - [internal/persistence/postgres/orchestration/mapping_store.go](../../../internal/persistence/postgres/orchestration/mapping_store.go)
  - [internal/reliability/outbox.go](../../../internal/reliability/outbox.go)
- **امتداد مرجعي في المشروع:** يبني هذا البحث على الأساس الموثق في [RECONCILIATION_SECURITY_AND_CONTROL_OFFICIAL_RESEARCH_AR.md](../../analysis/RECONCILIATION_SECURITY_AND_CONTROL_OFFICIAL_RESEARCH_AR.md) ويعالج الثغرتين المفتوحتين تحديداً بعد `P8`.

---

## 1. الخلاصة التنفيذية

تغطي الأولوية الأولى ثغرتين أمنيتين مباشرتين تلامسان سلامة الأثر المالي والبنية التحتية:

1. **ثغرة تفويض الدفتر المحاسبي (`LedgerID Authorization / BOLA`)** في مسار حل الهوية (`Identity Resolution`): يثق النظام بقيمة `ledger_id` القادمة من الحدث الخارجي دون التحقق من أنها مسموحة لربط النظام المتصل (`connected_systems`).
2. **خطر تزوير الطلب من جانب الخادم (`SSRF` و`DNS Rebinding`)** في ناشر الإشعارات (`SigningPublisher.Publish`) لـ `Transactional Outbox`: يقبل الناشر بروتوكولي `http` و`https` دون حجب الشبكات الداخلية أو المحلية أو نقاط Metadata السحابية، ودون فحص عنوان IP الفعلي عند الاتصال.

---

## 2. المحور الأول: تفويض الدفتر المحاسبي (`LedgerID`) ومنع `BOLA`

### 2.1 التأصيل من المصادر الرسمية الموثوقة

- **OWASP API Security Top 10 (2023) — `API1:2023 Broken Object Level Authorization (BOLA)`:**
  - تنص المواصفة على أن التحقق من هوية المتصل أو صلاحيته على مستوى المستأجر العام لا يكفي إذا استطاع المرسل تمرير معرّف كائن (`Object ID`) داخل الحمولة (مثل `ledger_id`) دون تحقق صريح من ارتباط هذا الكائن بالجهة المصرح لها.
  - يجب تنفيذ التحقق على مستوى كل كائن (`Object-Level Check`) بالاعتماد على ربط موثوق مخزن في الخادم، وليس بالثقة في القيمة الواردة من العميل/المصدر.
- **NIST SP 800-53 Rev. 5 — `AC-3 (Access Enforcement)` و`AC-6 (Least Privilege)`:**
  - يفرض ضابط `AC-3` تطبيق قرار التفويض على مستوى المورد/السجل الفردي (`Logical Access Enforcement`)، بينما يوجب `AC-6` منح الاتصال الخارجي الحد الأدنى من الدفاتر المحاسبية اللازمة لعمله فقط، بدلاً من منحه صلاحية ضمنية على أي دفتر داخل الشركة.
- **Microsoft Azure Architecture Center — Multitenant Isolation:**
  - يؤكد أن عزل المستأجرين يمتد إلى حدود السياق التشغيلي الفرعي (`Sub-tenant / Ledger Scope`)؛ فكل قناة واردة يجب أن تُربط بنطاق صريح مسموح به، ويُرفض أي طلب يخرج عن هذا النطاق بنمط `Fail-Closed`.

### 2.2 الفجوة الفعلية في الشيفرة الحالية

- في [internal/identity/resolver.go](../../../internal/identity/resolver.go)، يستدعي `Resolver.Resolve` دالة `ActiveBinding(ctx, sourceSystem, tenantID, companyID)` ثم يُسند القيمة الواردة من الحدث مباشرة: `resolved.LedgerID = ledgerID`.
- في [internal/persistence/postgres/orchestration/mapping_store.go](../../../internal/persistence/postgres/orchestration/mapping_store.go)، يقرأ استعلام `ActiveBinding` من جدول `connected_systems` الأعمدة `(tenant_id, company_id, source_system)` فقط، ولا يتحقق من قائمة أو حقل الدفاتر المسموحة لهذا الاتصال.

### 2.3 الضوابط المطلوبة للإغلاق

1. إضافة عمود/جدول ربط للدفاتر المسموحة في `connected_systems` (مثلاً `allowed_ledger_ids` أو جدول `connected_system_ledgers` مع دعم الدفتر الافتراضي عند اللزوم).
2. تحديث `ActiveBinding` و`Resolver.Resolve` للتحقق الصريح من أن `ledgerID` المطلوب ينتمي إلى الدفاتر المصرح بها لهذا الاتصال، وإرجاع `ErrUnauthorizedSourceBinding` (`Fail-Closed`) عند عدم التطابق.
3. إضافة اختبارات عزل سلبية (`Negative Integration Tests`) تثبت رفض حدث يحمل `ledger_id` تابعاً لشركة/دفتر آخر غير مصرح به للاتصال.

---

## 3. المحور الثاني: حماية `Outbox SigningPublisher` من `SSRF` و`DNS Rebinding`

### 3.1 التأصيل من المصادر الرسمية الموثوقة

- **OWASP Server-Side Request Forgery (SSRF) Prevention Cheat Sheet:**
  - يوصي بالجمع بين **قائمة السماح الصارمة (`Allowlist`)** للنطاقات/الوجهات المعتمدة عند الإمكان، و**الدفاع الشبكي العميق (`Network-Layer Defense`)** عند التعامل مع عناوين URL مخزنة.
  - يحذّر من الاكتفاء بفحص نص الرابط (`url.Parse`) أو فحص DNS المسبق قبل الاتصال؛ لأن المهاجم قد يستغل **إعادة ربط DNS (`DNS Rebinding` / ثغرة `TOCTOU`)** لإرجاع IP عام عند الفحص ثم IP داخلي (`127.0.0.1` أو `169.254.169.254`) لحظة إنشاء الاتصال.
  - يشدد على تعطيل إعادة التوجيه (`HTTP Redirects`) أو إعادة التحقق من كل قفزة (`Hop`)، وإلزام `HTTPS` في بيئة الإنتاج.
- **الوثائق الرسمية للغة Go — حزمة `net` (`net.Dialer.Control`):**
  - توفر Go آلية `net.Dialer.Control func(network, address string, c syscall.RawConn) error` التي تُنفَّذ **بعد** حسم DNS وقبل إجراء مصافحة TCP الفعلية، حيث يحمل المعامل `address` عنوان IP الفعلي المحسوم والمنفذ (`IP:port`).
  - يتيح فحص `net.IP` داخل `Control` حظر نطاقات IP الخاصة والمحجوزة لحظة الاتصال مباشرة، مما يغلق ثغرة `DNS Rebinding` بالكامل، مع حجب:
    - `Loopback` (`127.0.0.0/8`, `::1/128`)
    - `Private / RFC 1918 & RFC 4193` (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`)
    - `Link-Local & Cloud Metadata` (`169.254.0.0/16`, `fe80::/10`)
    - `Unspecified / Multicast / Carrier-Grade NAT` (`0.0.0.0/8`, `100.64.0.0/10`, إلخ).

### 3.2 الفجوة الفعلية في الشيفرة الحالية

- في [internal/reliability/outbox.go](../../../internal/reliability/outbox.go)، يكتفي `SigningPublisher.Publish` بـ `url.Parse` والتحقق من أن البروتوكول `http` أو `https` وأن `User == nil`، مع تعطيل التوجيه عبر `CheckRedirect` (`http.ErrUseLastResponse`).
- لا يوجد `net.Dialer.Control`، ولا حظر لنطاقات IP الداخلية/المحلية/Metadata، ولا إلزام لـ `HTTPS` في الإنتاج، ولا تحقق من `Allowlist` لنطاقات الوجهات.

### 3.3 الضوابط المطلوبة للإغلاق

1. إلزام `https` في بيئات غير التطوير (`APP_ENV != development/test`) ورفض `http` العادي.
2. تطبيق `net.Dialer.Control` داخل `http.Transport` الخاص بـ `SigningPublisher` لفحص عنوان IP المحسوم ورفض أي عنوان غير عام (`Loopback`, `Private`, `Link-Local`, `Multicast`, `Unspecified`, `100.64.0.0/10`).
3. دعم `Allowlist` للنطاقات/المضيفين المعتمدين لكل مستأجر أو على مستوى التهيئة، مع إبقاء منع إعادة التوجيه (`http.ErrUseLastResponse`).
4. كتابة اختبارات وحدة تثبت رفض `127.0.0.1`، `169.254.169.254`، `10.x`، `192.168.x`، و`[::1]` حتى عند استخدام أسماء نطاقات.

---

## 4. المراجع الرسمية المعتمدة

1. **OWASP API Security Top 10 (2023)** — *API1:2023 Broken Object Level Authorization*.
2. **OWASP Cheat Sheet Series** — *Server Side Request Forgery Prevention Cheat Sheet*.
3. **NIST SP 800-53 Rev. 5** — *Security and Privacy Controls for Information Systems and Organizations (`AC-3 Access Enforcement`, `AC-6 Least Privilege`)*.
4. **Go Standard Library Documentation (`pkg.go.dev/net`)** — *`net.Dialer.Control` & `net.IP` classification methods*.
5. **Microsoft Azure Architecture Center** — *Multitenant Architecture & Tenant Isolation Patterns*.
