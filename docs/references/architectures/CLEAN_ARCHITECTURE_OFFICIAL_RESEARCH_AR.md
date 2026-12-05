# دراسة تحليلية مرجعية: المعمارية النظيفة (`Clean Architecture`)

- **تاريخ الإعداد:** 2026-12-04
- **نوع الوثيقة:** بحث معماري معمّق مستند إلى المصادر الرسمية والموثوقة
- **المصادر الأولية المعتمدة:** Robert C. Martin (*The Clean Architecture* 2012, *Screaming Architecture* 2011, كتاب *Clean Architecture* 2017)، Microsoft Learn (*Common Web Application Architectures*)، Martin Fowler (*Humble Object*, *DIP in the Wild*, *Evolutionary Architecture*)
- **وثائق ذات صلة في المشروع:** [ARCHITECTURES_COMPARISON_AND_UNIFIED_GUIDE_AR.md](../../analysis/ARCHITECTURES_COMPARISON_AND_UNIFIED_GUIDE_AR.md)، [ONION_ARCHITECTURE_OFFICIAL_RESEARCH_AR.md](ONION_ARCHITECTURE_OFFICIAL_RESEARCH_AR.md)، [HEXAGONAL_ARCHITECTURE_OFFICIAL_RESEARCH_AR.md](HEXAGONAL_ARCHITECTURE_OFFICIAL_RESEARCH_AR.md)، [SIMILAR_AND_COMPLEMENTARY_ARCHITECTURES_OFFICIAL_RESEARCH_AR.md](SIMILAR_AND_COMPLEMENTARY_ARCHITECTURES_OFFICIAL_RESEARCH_AR.md)

---

## الفهرس

1. [التعريف والتأصيل الرسمي](#1-التعريف-والتأصيل-الرسمي)
2. [المشكلة التي تحلها والحاجة إليها](#2-المشكلة-التي-تحلها-والحاجة-إليها)
3. [المكونات والطبقات (الحلقات الأربع)](#3-المكونات-والطبقات-الحلقات-الأربع)
4. [كيف تعمل المعمارية النظيفة؟](#4-كيف-تعمل-المعمارية-النظيفة)
5. [القواعد الصارمة لتحقيق هدف المعمارية](#5-القواعد-الصارمة-لتحقيق-هدف-المعمارية)
6. [هل للمعمارية النظيفة دورة حياة؟](#6-هل-للمعمارية-النظيفة-دورة-حياة)
7. [الفوائد والإيجابيات مقابل السلبيات والقيود](#7-الفوائد-والإيجابيات-مقابل-السلبيات-والقيود)
8. [متى نستخدمها ومتى نتجنبها؟ وأين نستخدمها؟](#8-متى-نستخدمها-ومتى-نتجنبها-وأين-نستخدمها)
9. [الأخطاء الشائعة ومضادات الأنماط](#9-الأخطاء-الشائعة-ومضادات-الأنماط)
10. [المصادر الرسمية والموثوقة](#10-المصادر-الرسمية-والموثوقة)

---

## 1. التعريف والتأصيل الرسمي

**المعمارية النظيفة (`Clean Architecture`)** هي أسلوب معماري متمركز حول المجال (`Domain-Centric`) صاغه **روبرت سيسيل مارتن (`Robert C. Martin` — المعروف بـ `Uncle Bob`)** في مقالته التأسيسية في أغسطس 2012 بعنوان *"The Clean Architecture"* على مدونة Clean Coder، ثم فصّله توسعاً في كتابه المرجعي الصادر عام 2017 بعنوان *"Clean Architecture: A Craftsman's Guide to Software Structure and Design"*.

لم يخترع مارتن الفكرة من فراغ؛ بل صرّح في مقالته التأسيسية أن المعمارية النظيفة هي **توحيد وتوليف (`Synthesis`)** لعدد من الأفكار المعمارية السابقة التي تشترك جميعها في الهدف نفسه — **فصل الاهتمامات (`Separation of Concerns`) عبر تقسيم البرمجية إلى طبقات دائرية متحدة المركز**:

- **المعمارية السداسية (`Hexagonal Architecture` / `Ports and Adapters`)** لأليستر كوكبيرن (2005).
- **المعمارية البصلية (`Onion Architecture`)** لجيفري باليرمو (2008).
- **معمارية `Screaming Architecture`** لروبرت مارتن نفسه (2011).
- **نموذج `DCI` (`Data, Context, and Interaction`)** لتريغفي رينسكاوغ وجيمس كوبلين (2009).
- **نموذج `BCE` / `EBI` (`Boundary-Control-Entity`)** لإيفار ياكوبسون (1992).

> **الخلاصة التعريفية:** المعمارية النظيفة تقسّم النظام إلى دوائر متحدة المركز تتدرج من **السياسات عالية المستوى والأكثر استقراراً** في المركز (`Entities` و`Use Cases`) إلى **التفاصيل التقنية منخفضة المستوى والأكثر تقلباً** في المحيط الخارجي (`Interface Adapters` و`Frameworks & Drivers`)، مع خضوع جميع الأجزاء لقاعدة حاكمة واحدة هي **قاعدة الاعتماد (`The Dependency Rule`)**.

---

## 2. المشكلة التي تحلها والحاجة إليها

### 2.1 المشكلات الجذرية التي تعالجها

تظهر الحاجة إلى المعمارية النظيفة لمعالجة خمس علل مزمنة في الأنظمة التقليدية (مثل المعمارية الطبقية الكلاسيكية المعتمدة على قاعدة البيانات `Database-Driven Layered Architecture` أو أنظمة `Big Ball of Mud`):

1. **التبعية القسرية لقاعدة البيانات (`Database Coupling`):**
   في الأنظمة الطبقية التقليدية (`UI -> Business -> Data Access -> Database`)، يتدفق الاعتماد لأسفل نحو قاعدة البيانات، فتتشكل الكيانات وقواعد العمل حول جداول SQL وأطر ORM؛ مما يجعل تغيير قاعدة البيانات أو تطور مخططها مكلفاً ومدمراً لمنطق الأعمال.
2. **الارتهان لإطار العمل (`Framework Lock-in`):**
   عندما تتغلغل تعليقات إطار العمل (`Annotations/Attributes`) وحقناته ودواله داخل منطق العمل، يصبح النظام أسيراً لإطار ويب أو مكتبة معينة؛ وإذا تقادم الإطار أو تغيرت طريقة التوصيل (من Web MVC إلى REST API أو gRPC أو CLI)، يتعطل النظام أو يحتاج إعادة كتابة.
3. **تعذّر الاختبار السريع والمعزول (`Poor Testability`):**
   إذا كان منطق الأعمال مرتبطاً مباشرة بقاعدة البيانات أو خادم الويب أو واجهة المستخدم، فلن تتمكن من اختباره إلا بتشغيل منظومة ثقيلة كاملة؛ ما يبطئ الاختبارات ويجعلها هشة ومهملة.
4. **اختلاط السياسات بالتفاصيل (`Policy-Detail Tangling`):**
   تصبح القواعد المحاسبية أو التجارية الجوهرية مبعثرة بين متحكمات HTTP واستعلامات قاعدة البيانات وقوالب العرض، فيفقد الفريق القدرة على رؤية "ماذا يفعل النظام" (`Intent`).
5. **الالتزام المبكر بقرارات تقنية متقلبة:**
   كما يؤصل مارتن في كتابه *Clean Architecture*: في بداية المشروع، نعرف **أقل ما يمكن** عن القيود التقنية طويلة المدى، ولكننا نعرف **أكثر ما يمكن** عن قواعد الأعمال؛ لذا فإن إجبار الفريق على اختيار قاعدة بيانات أو إطار واجهة مبكراً ودمجه في قلب المنطق يعد خطأً استراتيجياً.

### 2.2 ما الحاجة إليها وما الفائدة المرجوة؟

تستهدف المعمارية النظيفة تحقيق **خمس خصائص معمارية صريحة** ذكرها مارتن في مقالته:

1. **الاستقلال عن أطر العمل (`Independent of Frameworks`):** إطار العمل أداة ملحقة وليس بنية يُبنى عليها النظام.
2. **قابلية الاختبار (`Testable`):** يمكن اختبار قواعد الأعمال بدون واجهة المستخدم، أو قاعدة البيانات، أو خادم الويب، أو أي عنصر خارجي.
3. **الاستقلال عن واجهة المستخدم (`Independent of UI`):** يمكن استبدال واجهة الويب بواجهة سطر أوامر (`CLI`) أو تطبيق جوال دون تعديل قواعد الأعمال.
4. **الاستقلال عن قاعدة البيانات (`Independent of Database`):** يمكن استبدال Oracle أو SQL Server بـ PostgreSQL أو MongoDB أو ملفات دون المساس بقواعد الأعمال؛ فـ **"قاعدة البيانات تفصيل (`The Database is a Detail`)"**.
5. **الاستقلال عن أي وكيل خارجي (`Independent of any external agency`):** لا تعرف قواعد الأعمال شيئاً عن العالم الخارجي أو بواباته.

> **مبدأ تأجيل القرارات (`Deferring Decisions`):** يقرّر مارتن أن *"المعمارية الجيدة تعظّم عدد القرارات التي لم تُتخذ بعد"*. فإبقاء قاعدة البيانات والويب وبروتوكولات النقل كـ"إضافات (`Plugins`)" على الحافة يتيح تأجيل اختيارها أو تبديلها بأقل كلفة.

---

## 3. المكونات والطبقات (الحلقات الأربع)

تتكون المعمارية النظيفة في نموذجها القياسي من **أربع حلقات متحدة المركز** (ويجوز زيادة عدد الحلقات في الأنظمة الضخمة ما دامت **قاعدة الاعتماد** محفوظة):

```mermaid
flowchart TB
    subgraph L4["Frameworks and Drivers (الأطر والمحركات — الأبعد)"]
        direction LR
        UI["Web / UI / CLI"]
        DB["Database Engine"]
        EXT["External APIs / Devices"]
    end

    subgraph L3["Interface Adapters (محولات الواجهات)"]
        direction LR
        CTRL["Controllers"]
        PRES["Presenters"]
        GATE["Gateways / Repositories Impl"]
    end

    subgraph L2["Application Business Rules (Use Cases / Interactors)"]
        direction LR
        IP["Input Ports"]
        UC["Use Case Interactor"]
        OP["Output Ports & Gateway Interfaces"]
    end

    subgraph L1["Enterprise Business Rules (Entities — المركز)"]
        ENT["Entities & Core Domain Rules"]
    end

    L4 -->|"يعتمد للداخل"| L3
    L3 -->|"يعتمد للداخل"| L2
    L2 -->|"يعتمد للداخل"| L1
```

### 3.1 الحلقة الأولى (المركز): الكيانات (`Entities` — `Enterprise Business Rules`)

- **الدور:** تمثل **قواعد الأعمال على مستوى المؤسسة (`Enterprise-wide Critical Business Rules`)**.
- **الطبيعة:** قد تكون كائنات تحتوي على دوال وبيانات (`Methods & Data`)، أو مجموعة من هياكل البيانات والدوال المجردة التي تجسد القواعد الأساسية التي تبقى صحيحة حتى لو لم يوجد أي تطبيق حاسوبي مؤتمت (مثل قواعد احتساب الفوائد، توازن القيد المحاسبي، أو صلاحية الفاتورة).
- **الاستقرار:** هي **أكثر حلقة استقراراً** في النظام؛ لا تتأثر بتغيير الشاشات أو قواعد البيانات أو آليات التوصيل أو حتى تغييرات تدفق حالة استخدام معينة.

### 3.2 الحلقة الثانية: حالات الاستخدام (`Use Cases` — `Application Business Rules`)

- **الدور:** تمثل **قواعد الأعمال الخاصة بالتطبيق (`Application-specific Business Rules`)**.
- **الطبيعة:** تغلّف وتنفّذ جميع حالات الاستخدام الخاصة بالنظام عبر كائنات تُسمى **`Interactors`**. ينسّق الـ `Interactor` تدفق البيانات من وإلى الـ `Entities`، ويوجهها لتنفيذ قواعد المؤسسة لتحقيق هدف حالة الاستخدام.
- **مكوناتها الحدية:**
  - **`Input Port` (منفذ الإدخال):** واجهة مجردة يستدعيها الـ `Controller` لتشغيل حالة الاستخدام، ويُنفّذها الـ `Interactor`.
  - **`Output Port` (منفذ الإخراج):** واجهة مجردة يستدعيها الـ `Interactor` لتسليم النتيجة، ويُنفّذها الـ `Presenter`.
  - **`Gateway / Repository Interfaces`:** واجهات مجردة تعرّفها طبقة حالات الاستخدام (أو النواة) لطلب حفظ أو استرجاع البيانات دون معرفة آلية التخزين.
  - **`Request Model` و`Response Model`:** هياكل بيانات بسيطة لنقل المدخلات والمخرجات عبر الحدود.
- **حدود التغيير:** لا يُفترض أن يتأثر هذا المستوى بتغييرات قاعدة البيانات أو واجهة المستخدم أو الأطر، لكنه قد يتغير إذا تغيرت متطلبات سير عمل التطبيق نفسه.

### 3.3 الحلقة الثالثة: محولات الواجهات (`Interface Adapters`)

- **الدور:** طبقة من المحولات التي **تترجم البيانات** من الصيغة الأنسب لـ `Use Cases` و`Entities` إلى الصيغة الأنسب للجهات الخارجية (مثل قاعدة البيانات أو الويب)، وبالعكس.
- **مكوناتها الرسمية عند مارتن:**
  - **`Controllers`:** تستقبل المدخلات من آلية التوصيل (مثل HTTP Request)، وتفك تغليفها، وتحولها إلى `Request Model` بسيط، ثم تمررها إلى `Input Port` الخاص بحالة الاستخدام.
  - **`Presenters`:** تستقبل `Response Model` عبر `Output Port` من حالة الاستخدام، وتحوله إلى **`ViewModel`** مهيأ تماماً للعرض (نصوص منسقة، أعلام إظهار/إخفاء، تنسيقات تاريخ) بحيث تصبح الواجهة (`View`) كائناً متواضعاً (`Humble Object`).
  - **`Gateways` / `Repository Implementations`:** تنفذ واجهات الوصول للبيانات المعرّفة في الحلقات الداخلية، وتترجم بين كائنات المجال/الطلبات وبين استعلامات SQL أو محركات ORM أو عملاء APIs الخارجية.

### 3.4 الحلقة الرابعة (المحيط): الأطر والمحركات (`Frameworks and Drivers`)

- **الدور:** الطبقة الأبعد التي تضم الأدوات والتقنيات الفعلية: إطار الويب (`Gin`, `ASP.NET Core`, `Spring`)، محرك قاعدة البيانات (`PostgreSQL`, `SQLite`)، واجهات المستخدم (`React`, `Flutter`)، رسائل الشبكة، والأجهزة.
- **قاعدة الحجم:** يشدد مارتن على أنه لا ينبغي كتابة الكثير من الشيفرة هنا؛ تقتصر غالباً على **شيفرة الربط (`Glue Code`)** التي توصل الإطار بالحلقة الثالثة.

### 3.5 مكون `Main` (نقطة التجميع — `The Composition Root`)

في كتابه *Clean Architecture* (الفصل 26: *The Main Component*)، يوضح مارتن وجود مكون خاص يقع **في أقصى الخارج (خلف الأطر والمحركات)** هو **`Main`**:

- يُعامل `Main` بوصفه **إضافة (`Plugin`)** للتطبيق؛ وظيفته الوحيدة إنشاء كل المصانع والاستراتيجيات والمحولات (`Controllers`, `Gateways`, `Presenters`, `DB Connections`) وحقنها عبر المنافذ في الحلقات الداخلية، ثم تسليم التحكم للمستوى الأعلى في النظام.
- يمكن استبدال `Main` حسب البيئة (بيئة تطوير، بيئة اختبار، بيئة إنتاج) دون تعديل أي حلقة داخلية.

---

## 4. كيف تعمل المعمارية النظيفة؟

### 4.1 قاعدة الاعتماد (`The Dependency Rule`)

هي القانون الأعلى والملزم في المعمارية النظيفة:

> **"يجب أن تتجه تبعيات الشيفرة المصدرية (`Source Code Dependencies`) إلى الداخل فقط. لا يمكن لأي شيء في دائرة داخلية أن يعرف شيئاً على الإطلاق عن أي شيء في دائرة خارجية."**

وبتفصيل أعمق:

- لا يجوز ذكر اسم أي صنف (`Class`)، أو دالة (`Function`)، أو متغير (`Variable`)، أو حزمة (`Package`)، أو أي كيان برمجي معرّف في دائرة خارجية داخل شيفرة دائرة داخلية.
- كذلك يجب ألا تعبر **صيغ البيانات** المستخدمة في دائرة خارجية إلى دائرة داخلية، خاصة إذا كانت تلك الصيغ مولّدة بواسطة إطار عمل خارجي (مثل صفوف جدول قاعدة بيانات `SQL Rows` أو نماذج `ORM` أو كائنات `HTTP Request`).

### 4.2 المفارقة المعمارية: تدفق التحكم مقابل اتجاه التبعية

كيف يستدعي `Use Case Interactor` (الداخلي) كلاً من `Presenter` أو `Database Gateway` (الخارجيين) إذا كان ممنوعاً عليه الاعتماد على الحلقات الخارجية؟

الحل هو **مبدأ عكس التبعية (`Dependency Inversion Principle - DIP`)** باستخدام **تعدد الأشكال الديناميكي (`Dynamic Polymorphism`)**:

```mermaid
sequenceDiagram
    autonumber
    participant Web as "Web Framework (L4)"
    participant Ctrl as "Controller (L3)"
    participant IP as "Input Port Interface (L2)"
    participant UC as "UseCase Interactor (L2)"
    participant ENT as "Entity (L1)"
    participant GW_IF as "Gateway Interface (L2)"
    participant GW as "DB Gateway Impl (L3)"
    participant OP as "Output Port Interface (L2)"
    participant Pres as "Presenter (L3)"

    Web->>Ctrl: "HTTP Request"
    Ctrl->>IP: "call execute(RequestModel)"
    Note right of IP: "Controller depends inward on Input Port"
    IP-->>UC: "dispatched to Interactor"
    UC->>GW_IF: "findEntity(id)"
    Note right of GW_IF: "UseCase calls interface owned by L2"
    GW_IF-->>GW: "implemented in L3 (DIP)"
    GW-->>UC: "returns Entity / Data"
    UC->>ENT: "applyEnterpriseRules()"
    UC->>GW_IF: "save(Entity)"
    UC->>OP: "present(ResponseModel)"
    Note right of OP: "Control flows outward, dependency points inward"
    OP-->>Pres: "implemented by Presenter in L3"
    Pres-->>Web: "ViewModel / HTTP Response"
```

1. **تدفق التحكم (`Control Flow`):** يبدأ من الخارج (`Web -> Controller`)، يدخل إلى الوسط (`Input Port -> UseCase Interactor -> Entity`)، ثم يخرج عند استدعاء الـ `Gateway` والـ `Output Port -> Presenter -> View`.
2. **اتجاه التبعية (`Source Dependency`):** كل الأسهم البرمجية (`import` / `reference`) تشير **عكس** تدفق الخروج، أي **نحو الداخل فقط**:
   - `Controller` (L3) يستورد `Input Port` و`RequestModel` (L2).
   - `UseCase Interactor` (L2) يستورد `Entity` (L1) ويعرف فقط واجهتي `Gateway` و`Output Port` المعرّفتين في L2 نفسه.
   - `DB Gateway` و`Presenter` (L3) يستوردان واجهتي `Gateway` و`Output Port` (L2) لتنفيذهما.

### 4.3 عبور الحدود (`Crossing Boundaries`) ونمط الكائن المتواضع (`Humble Object`)

- **ما الذي يعبر الحدود؟** يجب أن تكون البيانات التي تعبر بين الحلقات **هياكل بيانات بسيطة ومعزولة (`Simple Isolated Data Structures`)** — مثل `DTOs` أو `Structs` أساسية أو معاملات بدائية (`RequestModel`, `ResponseModel`). لا يُسمح بتمرير `Entity` مباشر إلى طبقة العرض لئلا تُستدعى أساليبه أو يُقرن الـ UI به، ولا يُسمح بتمرير صف قاعدة بيانات (`Database Row`) إلى الـ `Use Case` لأن ذلك سيجبر الـ `Use Case` على معرفة بنية الجدول الخارجي.
- **نمط الكائن المتواضع (`Humble Object` — Gerard Meszaros / Martin Fowler):** تُقسّم النقاط الصعبة الاختبار (مثل الواجهة الرسومية `View` أو `SQL Adapter`) إلى:
  1. **جزء قابل للاختبار (`Presenter` / `Interactor`):** يحتوي على كل منطق التنسيق والقرارات القابل للاختبار بالوحدات.
  2. **جزء متواضع (`Humble View` / `Humble Framework Glue`):** لا يحتوي على منطق تقريباً؛ يكتفي بنسخ قيم `ViewModel` إلى الشاشة أو استدعاء `SQL` البسيط.

### 4.4 المعمارية الصارخة (`Screaming Architecture`)

في مقالته *"Screaming Architecture"* (2011)، يقرّر مارتن أن بنية المجلدات العليا في النظام يجب أن تصرخ بما **يفعله النظام مجالياً** (مثل `Accounting`, `Invoicing`, `Inventory`, `Billing`) لا بالأطر التقنية التي يستخدمها (`Rails`, `Spring`, `Models/Views/Controllers`). فكما يُظهر المخطط المعماري لمبنى فوراً أنه كنيسة أو مكتبة أو منزل قبل التفكير في نوع الطوب، يجب أن تبرز المعمارية النظيفة **حالات الاستخدام والكيانات** كعناصر من الدرجة الأولى، وتتعامل مع إطار الويب وقاعدة البيانات كأدوات توصيل ثانوية.

---

## 5. القواعد الصارمة لتحقيق هدف المعمارية

لضمان ألا تتحول المعمارية النظيفة إلى مجرد أسماء مجلدات شكلية، يجب فرض القواعد الآتية بصرامة:

| الرمز | القاعدة الملزمة | الغرض المعماري | وسيلة التحقق العملية |
| :--- | :--- | :--- | :--- |
| **`CA-01`** | **قاعدة الاعتماد الصفرية للداخل (`Dependency Rule`)** | منع تسرّب تفاصيل الأطر وDB والـ UI إلى `Entities` و`Use Cases`. | فحص الاستيرادات (`Imports`) بالتحليل الساكن (`ArchUnit`, `depguard`, `NetArchTest`). |
| **`CA-02`** | **ملكية المنافذ للداخل (`Inward Port Ownership`)** | ضمان تحقق `DIP`: يجب تعريف واجهات `Input Port` و`Output Port` و`Gateway` داخل حلقة `Use Cases` (أو النواة)، لا بجانب تطبيقها الخارجي. | مراجعة حزمة تعريف الواجهة مقابل حزمة التنفيذ. |
| **`CA-03`** | **عزل بيانات عبور الحدود (`Boundary Data Isolation`)** | منع إرسال `DB Entities / ORM Models` للداخل ومنع إرسال `Domain Entities` مباشرة للعرض الخارجي؛ استخدام `RequestModel / ResponseModel / ViewModel`. | التحقق من توقيعات المنافذ (`Port Signatures`) وعدم وجود أنواع خارجية فيها. |
| **`CA-04`** | **تجريد `Entities` عن حالات الاستخدام** | إبقاء قواعد المؤسسة مستقلة عن سير عمل تطبيق معين (`Application-agnostic`) حتى لا ينكسر قلب العمل بتغير واجهة أو سير عمل. | فحص أن `Entities` لا تستورد حزم `Use Cases`. |
| **`CA-05`** | **تجميع الجذر في `Main` (`Composition Root`)** | منع الكيانات وحالات الاستخدام من إنشاء محولات البنية التحتية (`new PostgresRepo()`) داخلها، وحصر الحقن في `Main`. | فحص خلو النواة من `Instantiation` لمكونات L3/L4. |
| **`CA-06`** | **تطبيق `Humble Object` على الحواف** | منع تسلل منطق الأعمال إلى `Controllers` و`Presenters` و`SQL Queries` و`Views`. | جعل `Controllers` و`Views` نحيفة جداً بلا تفرعات أعمال. |
| **`CA-07`** | **مبادئ المكونات والاعتماديات (`REP, CCP, CRP` & `ADP, SDP, SAP`)** | منع الدورات الاعتمادية (`Cycles`) وضمان أن تتجه التبعيات من المكونات الأقل استقراراً (`I ≈ 1`) نحو المكونات الأكثر استقراراً وتجريداً (`I ≈ 0, A ≈ 1`). | رسم مخطط الاعتمادية (`Dependency Graph`) والتأكد من كونه `DAG` بلا دورات. |
| **`CA-08`** | **الاختبار الكامل للنواة في الذاكرة** | إثبات الاستقلال الفعلي عبر تشغيل اختبارات `Entities` و`Use Cases` بمضاعفات اختبارية (`Test Doubles/Fakes`) دون أي بنية تحتية. | تشغيل جناح اختبارات النواة دون Docker أو DB أو شبكة. |

---

## 6. هل للمعمارية النظيفة دورة حياة؟

**الإجابة العلمية الدقيقة من المصادر الرسمية:**
المعمارية النظيفة هي **نمط/بنية تنظيمية للشيفرة والاعتماديات (`Architectural Pattern / Structure`)** وليست منهجية لإدارة دورة حياة تطوير البرمجيات (`SDLC` مثل Waterfall أو Scrum). ومع ذلك، يظهر مفهوم "دورة الحياة" عند العمل بها عبر **ثلاثة أبعاد متكاملة**:

### 6.1 دورة حياة الطلب في وقت التشغيل (`Runtime Execution Lifecycle`)

يمر كل طلب عبر دورة محددة من الحافة إلى النواة ثم العودة:

1. **الاستقبال والترجمة الأولية (`L4 -> L3`):** يستقبل إطار العمل (Web/CLI/Queue) الحدث، ويسلّمه إلى `Controller` الذي يستخلص المدخلات ويحولها إلى `RequestModel`.
2. **عبور منفذ الإدخال (`L3 -> L2`):** يستدعي الـ `Controller` واجهة `Input Port`.
3. **تنسيق حالة الاستخدام واستدعاء الكيانات (`L2 <-> L1`):** يجلب الـ `Interactor` الكيانات عبر `Gateway Interface` (المطبق في L3)، ثم يطبّق قواعد العمل داخل `Entities` (L1)، ويحفظ التغييرات عبر الـ `Gateway`.
4. **عبور منفذ الإخراج والتنسيق النهائي (`L2 -> L3 -> L4`):** يبني الـ `Interactor` نموذج `ResponseModel` ويمرره إلى `Output Port`؛ يتولاه الـ `Presenter` (L3) ليحوّله إلى `ViewModel` يعرضه الـ `View`/إطار الاستجابة (L4).

### 6.2 دورة حياة التبني والتطور المعماري (`Adoption & Evolutionary Lifecycle`)

عند اعتماد المعمارية النظيفة في حياة المشروع البرمجي، تمر عبر مراحل هندسية طبيعية (وفق مبادئ *Clean Architecture* ومفهوم *Evolutionary Architecture* عند نيل فورد ومارتن فاولر):

1. **التأسيس وتأجيل التفاصيل (`Inception / Deferral`):** البدء بـ `Entities` و`Use Cases` وواجهات المنافذ واختبارها بالذاكرة قبل التثبيت النهائي لنوع قاعدة البيانات أو الإطار.
2. **تركيب المحولات وإطلاق النظام (`Wiring & Delivery`):** بناء `Interface Adapters`، وتجميعها في `Main` (`Composition Root`) لتشغيل التطبيق الحقيقي.
3. **الحماية المستمرة (`Continuous Governance via Fitness Functions`):** منع التآكل المعماري بمرور الزمن عبر اختبارات معمارية مؤتمتة في مسار `CI/CD` تفحص اتجاه الاعتماديات ومنع الدورات (`ADP`) ومنع تسرّب الحلقات.
4. **التطور واستبدال التفاصيل أو التفكيك (`Evolution & Extraction`):** عندما تنضج التقنية أو تتغير (تبديل ORM، ترقية إطار ويب، استخراج مجموعة `Use Cases` و`Entities` إلى خدمة مستقلة)، يتم استبدال الحلقة الخارجية دون المساس بقلب المجال.

### 6.3 دورة حياة الكائنات والاعتماديات (`Dependency & Object Lifetimes`)

لأن النواة معزولة عن آليات التشغيل، تتولى الحلقة الأبعد (**`Main` / `DI Container`**) إدارة دورة حياة الكائنات في الذاكرة (مثل `Singleton` للمحولات عديمة الحالة والـ `Connection Pools`، و`Scoped/Per-Request` لـ `Unit of Work` أو جلسات المعاملات، و`Transient` لبعض الـ `Interactors/Presenters`) دون أن تعلم الحلقات الداخلية شيئاً عن حاوية الحقن نفسها.

---

## 7. الفوائد والإيجابيات مقابل السلبيات والقيود

### 7.1 الإيجابيات والفوائد المثبتة

1. **اختبارية فائقة وسريعة (`Superior Testability`):** تشغيل آلاف اختبارات الوحدة والقبول على `Entities` و`Use Cases` في أجزاء من الثانية دون قاعدة بيانات أو خادم ويب.
2. **عمر أطول واستدامة أعلى للتطبيق (`Longevity`):** تحمي النواة من تقادم التقنيات؛ فالأطر وقواعد البيانات تتغير كل بضع سنوات بينما تبقى قواعد العمل لعقود.
3. **وضوح الغرض وتمركز المجال (`Screaming Intent`):** عزل حالات الاستخدام كوحدات صريحة (`Interactors`) يسهل قراءة وفهم متطلبات العمل ومراجعة التعديلات.
4. **مرونة استبدال التقنيات (`Plug-in Flexibility`):** يمكن تطوير النظام بقاعدة بيانات ذاكرية (`In-Memory`) في الأسابيع الأولى ثم توصيل `PostgreSQL` لاحقاً، أو تقديم الواجهة نفسها عبر Web وCLI وWorker.
5. **تسهيل العمل المتوازي للفرق:** بعد الاتفاق على حدود `Input/Output Ports` و`Gateways`، يعمل فريق الواجهة وفريق قواعد البيانات وفريق منطق الأعمال بالتوازي.

### 7.2 السلبيات والعيوب والتكاليف العملية

1. **كثرة الشيفرة النمطية وطبقات التحويل (`Boilerplate & Mapping Overhead`):** الحاجة لتعريف `RequestModel`, `ResponseModel`, `ViewModel`, `DTOs`, و`DB Entities` مع محولات تحويل (`Mappers`) بين كل حلقة وأخرى، وهو ما يضاعف عدد الملفات والأنواع في المهام البسيطة.
2. **التعقيد الهندسي المفرط في المشاريع البسيطة (`Over-engineering for CRUD`):** في تطبيقات العرض والإدخال البسيطة، تصبح طبقة `UseCase` مجرد تمرير فارغ (`Pass-through`) بين `Controller` و`Repository` دون منطق عمل حقيقي يبرر الكلفة.
3. **زيادة مسارات التتبع غير المباشر (`Indirection`):** التنقل عبر الواجهات (`Controller -> InputPort -> Interactor -> OutputPort -> Presenter`) قد يربك المطورين الجدد ويصعّب تتبع الكود بالقفز السريع مقارنة بالنداء المباشر.
4. **صعوبة التعامل مع استعلامات القراءة المعقدة (`Reporting / Read Queries`):** تمرير استعلامات التقارير والفرز والترقيم (`Pagination/Filtering`) عبر كيانات غنية قد يضر بالأداء ويؤدي إلى مشكلة `N+1`، مما يضطر المعماري لدمجها مع `CQRS` لتجاوز النواة في مسار القراءة.
5. **التطبيق الحرفي الأعمى (`Cargo-Cult Clean Architecture`):** نسخ بنية مجلدات جاهزة (مثل `Entities / UseCases / Presenters`) لكل ميزة دون فهم **قاعدة الاعتماد**، فينتج نظام معقد شكلياً ومترابط داخلياً بالوقت نفسه.

---

## 8. متى نستخدمها ومتى نتجنبها؟ وأين نستخدمها؟

### 8.1 متى نستخدمها؟

- **الأنظمة المعقدة مجالياً وطويلة العمر (`Long-lived Complex Systems`):** التي يُتوقع أن تستمر لسنوات وتتطور فيها قواعد العمل باستمرار بينما تتغير التقنيات المحيطة.
- **عندما يكون منطق العمل جوهرياً وحرجاً:** مثل الأنظمة المالية، المحاسبية، التأمينية، الرعاية الصحية، ومحركات التسعير والضرائب.
- **تعدد قنوات التوصيل أو التخزين:** أنظمة تُستدعى عبر REST API وgRPC وCLI ومهام دفعية (`Batch Jobs`)، أو تتكامل مع محركات ومزودين متعددين.
- **عند وجود متطلب صارم للاختبار الآلي السريع والموثوق** بعيداً عن بيئة البنية التحتية.

### 8.2 متى نتجنبها؟

- **تطبيقات `CRUD` البسيطة أو النماذج الأولية السريعة (`MVPs / Prototypes` قصيرة العمر):** حيث كلفة الشيفرة النمطية تتجاوز قيمة العزل.
- **السكريبتات الصغيرة أو أدوات الأتمتة المؤقتة.**
- **الخدمات التمريرية الخالصة (`Pure Data-Piping / Proxy Services`):** التي لا تملك قواعد أعمال غنية (`Enterprise Rules`) تُحفظ في النواة.
- **الأنظمة المهيمن عليها بعمليات قراءة وتقارير ثقيلة:** إلا إذا طُبقت على جانب الأوامر فقط (`Write Side`) أو استُبدلت بـ `Vertical Slice Architecture` مع `CQRS`.

### 8.3 أين نستخدمها؟ (النطاق والمجالات ومستوى التطبيق)

1. **على مستوى البنية الكلية (`Micro vs Macro Architecture`):**
   - المعمارية النظيفة هي **معمارية على مستوى الوحدة/الخدمة (`In-the-small / Service-level Architecture`)**، وليست بنية توزيع عبر الشبكة بذاتها.
   - تُطبّق **داخل كل `Microservice` معقّد**، أو **داخل كل سياق محدود (`Bounded Context` / `Module`) في نظام `Modular Monolith`**.
2. **في أي نوع من الأنظمة والبيئات البرمجية؟**
   - الخدمات الخلفية للمؤسسات (`Enterprise Backends`: Java/Spring, C#/.NET, Go, TypeScript/NestJS, Python).
   - تطبيقات الأجهزة الذكية المعقدة (`iOS/Android/Flutter`) عندما تكون هناك قواعد أعمال محلية غنية وتخزين محلي ومزامنة معقدة (مع مراعاة بساطة الطبقات في الشاشات الساكنة).
   - الأنظمة المحاسبية والمصرفية وأنظمة إدارة الموارد (`ERP`) ومنصات التجارة الإلكترونية الكبيرة.

---

## 9. الأخطاء الشائعة ومضادات الأنماط

1. **نموذج الكيانات الهزيل (`Anemic Entities`):** إفراغ `Entities` من السلوك والقواعد وتحويلها إلى حقول بيانات صماء (`Getters/Setters`) وتكديس كل القواعد في `Interactors`.
2. **انتهاك قاعدة الاعتماد عبر التضمين الضمني (`Leaky Abstractions`):** وضع وسوم قواعد البيانات (`gorm`, `sql`, `bson`, `JPA @Entity`) أو وسوم JSON الخاصة بـ HTTP داخل `Entities` (L1).
3. **إدخال `Presenters` و`Output Ports` حين لا حاجة لها:** في واجهات API بسيطة تعيد JSON قياسياً، قد يؤدي فرض `OutputPort -> Presenter -> ViewModel` منفصل لكل حالة استخدام إلى تضخم غير مبرر؛ والأفضل تقييم الحاجة الفعلية عند تعدد صيغ العرض أو تعقده.
4. **اختراق الـ `Interactor` مباشرة من `Presenter` أو `DB`:** استدعاء حالة استخدام أخرى بطريقة متشابكة أو كسر اتجاه التدفق المعتمد.
5. **تسمية المجلدات كـ `Clean Architecture` مع كسر الحدود:** استيراد `Framework` أو `ORM Context` داخل `Use Cases` باسم التبسيط.

---

## 10. المصادر الرسمية والموثوقة

1. **Robert C. Martin (Uncle Bob) — The Clean Architecture (2012):**
   - المقالة التأسيسية على مدونة Clean Coder: <https://blog.cleancoder.com/uncle-bob/2012/08/13/the-clean-architecture.html>
2. **Robert C. Martin (Uncle Bob) — Screaming Architecture (2011):**
   - مقالة *Screaming Architecture*: <https://blog.cleancoder.com/uncle-bob/2011/09/30/Screaming-Architecture.html>
3. **Robert C. Martin (2017):**
   - *Clean Architecture: A Craftsman's Guide to Software Structure and Design* (Prentice Hall / Pearson — الفصول الخاصة بـ Dependency Rule، Component Principles `REP/CCP/CRP` و`ADP/SDP/SAP`، `Humble Object`، `The Main Component`، *"The Database is a Detail"*، و*"The Web is a Detail"*).
4. **Microsoft Learn — Architect Modern Web Applications with ASP.NET Core and Azure:**
   - Common Web Application Architectures (Clean Architecture & Dependency Inversion): <https://learn.microsoft.com/en-us/dotnet/architecture/modern-web-apps-azure/common-web-application-architectures>
5. **Martin Fowler — Supporting Architecture & Design Patterns:**
   - Humble Object Pattern: <https://martinfowler.com/bliki/HumbleObject.html>
   - DIP in the Wild: <https://martinfowler.com/articles/dipInTheWild.html>
   - Foreword to *Building Evolutionary Architectures*: <https://martinfowler.com/articles/building-evolutionary-architecture-foreword.html>
