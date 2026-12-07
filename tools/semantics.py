"""Original field notes and error conditions for the Syrve Cloud reference."""

import re
from html import unescape

# Descriptions shared by fields with the same wire meaning. Contextual overrides
# below take priority where Syrve uses the same JSON name in different ways.
FIELDS = {
    "accountingCategoryId": "Идентификатор категории бухгалтерского учёта.",
    "address": "Адрес объекта. Состав адреса зависит от связанной модели.",
    "amount": "Количество в единице измерения позиции, если поле относится к товару. Для платежа — денежная сумма.",
    "amountFactor": "Коэффициент пересчёта количества.",
    "amountIndependentOfParentAmount": "Количество компонента рассчитывается независимо от количества основного блюда.",
    "amountUnit": "Единица измерения количества товара.",
    "amountUnitId": "Идентификатор единицы измерения товара.",
    "apiKey": "Ключ из раздела «Интеграции → API Keys» в Syrve App. Определяет доступные приложению организации.",
    "apiLogin": "Логин API для устаревшего обмена v1. Для нового подключения используйте учётные данные v2.",
    "appId": "UUID приложения, зарегистрированного на портале разработчика Syrve.",
    "article": "Артикул для поиска и сопоставления позиции с внешним каталогом.",
    "asyncMode": "Признак асинхронного режима. При включении учитывайте формат результата этого метода.",
    "barcodes": "Штрихкоды, закреплённые за товаром.",
    "buttonImageUrl": "URL изображения кнопки позиции в кассовом интерфейсе.",
    "canBuyFromCashdesk": "Разрешает продажу позиции через кассу.",
    "canSetOpenPrice": "Разрешает вручную указать цену при продаже.",
    "chequePrintable": "Определяет, печатать ли позицию в чеке.",
    "clientSecret": "Секрет зарегистрированного приложения. Передаётся при обмене учётных данных на токен.",
    "code": "Код записи в соответствующем справочнике. Для ошибок назначение указано в модели ошибки.",
    "combos": "Список комбо, связанных с текущей записью.",
    "comment": "Свободный комментарий к записи или операции.",
    "conception": "Концепция, к которой отнесена запись.",
    "containerId": "Идентификатор фасовки или тары товара.",
    "correlationId": "Идентификатор вызова для диагностики и обращения в поддержку.",
    "counteragent": "Контрагент, участвующий в операции.",
    "createdAt": "Дата и время создания записи.",
    "date": "Дата, к которой относится запись или операция.",
    "dateCreated": "Дата и время создания записи.",
    "dateFrom": "Начальная граница периода.",
    "dateModified": "Дата и время последнего изменения записи.",
    "dateTo": "Конечная граница периода.",
    "defaultSalePrice": "Цена продажи по умолчанию для товара.",
    "defaultStore": "Склад, используемый по умолчанию.",
    "deleted": "Указывает, помечена ли запись как удалённая.",
    "description": "Текстовое описание записи.",
    "details": "Дополнительные данные, уточняющие результат или ошибку.",
    "discountSum": "Денежная сумма скидки.",
    "documentId": "Идентификатор документа. Для изменения существующего документа используйте ID из чтения этого типа документа.",
    "documentNumber": "Номер документа для отображения и поиска.",
    "dueDate": "Крайний срок исполнения или оплаты, в зависимости от вида документа.",
    "email": "Адрес электронной почты.",
    "error": "Код ошибки либо вложенный объект с подробностями.",
    "errorCode": "Уточняющий машинный код ошибки.",
    "errorDescription": "Описание причины ошибки, возвращённое Syrve.",
    "errorInfo": "Данные об ошибке обработки операции.",
    "errorReason": "Причина, по которой не завершилась обработка команды.",
    "eventType": "Тип события. По нему выбирают модель данных вебхука.",
    "expenseAccount": "Счёт, на который относят расход.",
    "externalData": "Внешние данные, привязанные к записи интеграцией.",
    "externalMenuId": "Идентификатор внешнего меню.",
    "filters": "Условия, по которым отбираются записи.",
    "httpStatusCode": "HTTP-статус, продублированный в JSON ошибки.",
    "id": "Идентификатор этой записи в Syrve Cloud.",
    "includeDisabled": "Добавляет в выборку отключённые записи.",
    "includeDeleted": "Добавляет в выборку удалённые записи.",
    "isAutomatic": "Признак автоматического формирования записи или выполнения действия.",
    "isDeleted": "Указывает, помечена ли запись как удалённая.",
    "isEditable": "Указывает, разрешено ли редактирование записи.",
    "isHidden": "Указывает, скрыта ли запись.",
    "isIntegrationError": "Отмечает ошибку, которую ответ относит к интеграции.",
    "items": "Элементы коллекции. Формат одного элемента задаёт вложенная модель.",
    "labels": "Метки, присвоенные записи.",
    "language": "Язык, на котором запрашиваются локализованные данные.",
    "limit": "Верхняя граница числа элементов в одной странице выдачи.",
    "message": "Текст, которым Syrve поясняет результат операции.",
    "middleName": "Отчество или среднее имя.",
    "modifiedAt": "Дата и время последнего изменения записи.",
    "name": "Отображаемое наименование записи.",
    "num": "Номер записи.",
    "number": "Номер записи или документа.",
    "offset": "Число записей, пропускаемых с начала выборки. Ноль соответствует первой позиции.",
    "op": "Оператор сравнения значения поля с условием фильтра.",
    "order": "Данные заказа. Состав позиций, оплат и других блоков задаёт вложенная модель.",
    "orderId": "Идентификатор заказа в Syrve Cloud.",
    "orderInfo": "Сведения о заказе, включая текущее состояние обработки, если оно входит в модель.",
    "organizationId": "Идентификатор организации, в рамках которой выполняется запрос или хранится запись.",
    "organizationIds": "Организации, по которым запрашиваются данные.",
    "organizations": "Организации, попавшие в ответ с учётом прав API-ключа и параметров запроса.",
    "parentId": "Идентификатор родительской записи в иерархии.",
    "payments": "Оплаты, относящиеся к заказу или документу.",
    "phone": "Телефон, связанный с записью.",
    "price": "Цена позиции в контексте этого документа или каталога.",
    "priceCategoryId": "Идентификатор ценовой категории.",
    "processed": "Указывает, обработана ли запись или операция.",
    "product": "Товар, к которому относится позиция.",
    "productArticle": "Артикул товара для сопоставления и поиска.",
    "productId": "Идентификатор карточки товара в номенклатуре.",
    "productSize": "Размер товара для этой позиции.",
    "productSizeId": "Идентификатор размера товара.",
    "returnAdditionalInfo": "Расширяет сведения об организации, например добавляет версию RMS и адрес.",
    "returnExternalData": "Ключи внешних данных, которые нужно включить в ответ.",
    "revenueAccount": "Счёт, на который относят доход.",
    "revision": "Версия записи для выгрузки изменений и синхронизации.",
    "sizeId": "Идентификатор размера позиции.",
    "sku": "Артикул позиции в каталоге.",
    "splittable": "Указывает, можно ли делить позицию.",
    "startRevision": "Ревизия, от которой запрашиваются изменения.",
    "status": "Состояние записи в её жизненном цикле. Допустимые значения задаёт модель статуса.",
    "storageFrom": "Склад, с которого списывается или перемещается товар.",
    "storageTo": "Склад, на который поступает товар.",
    "store": "Склад, к которому относится запись.",
    "storeFrom": "Склад-источник перемещения.",
    "storeTo": "Склад-получатель перемещения.",
    "sum": "Денежная сумма по позиции или документу.",
    "sumWithoutVat": "Денежная сумма без НДС.",
    "tags": "Теги, присвоенные записи.",
    "terminalGroupId": "Идентификатор группы терминалов Syrve POS.",
    "terminalGroupIds": "Идентификаторы групп терминалов Syrve POS.",
    "token": "Сессионный JWT. SDK передаёт его в заголовке Authorization как Bearer-токен.",
    "totalCount": "Общее число записей, удовлетворяющих запросу, до разбиения на страницы.",
    "type": "Вид записи или операции. Его значение выбирает допустимую модель либо вариант обработки.",
    "uiMessage": "Текст ошибки, предназначенный для интерфейса.",
    "userCreated": "Пользователь, создавший запись.",
    "userModified": "Пользователь, изменивший запись последним.",
    "value": "Значение поля, настройки или условия фильтра.",
    "values": "Значения поля, настройки или условия фильтра.",
    "vatPercent": "Ставка НДС в процентах.",
    "version": "Версия контракта, модели данных или записи в рамках этого метода.",
    "appearance": "Требования к внешнему виду, оформлению и подаче блюда.",
    "assignedStores": "Склады, назначенные местами приёмки.",
    "cardTrack": "Данные дорожки карты в функции идентификации гостя.",
    "childModifiersHaveMinMaxRestrictions": "Разрешает задать дочерним модификаторам собственные пределы количества помимо общих для группы.",
    "children": "Дочерние элементы текущего узла. В дереве техкарты это вложенные ингредиенты или компоненты.",
    "color": "Цвет записи или элемента интерфейса в формате соответствующей модели.",
    "completeBefore": "Ожидаемая дата и время исполнения заказа.",
    "coordinates": "Координаты точки доставки. Передавайте долготу и широту вместе.",
    "count": "Количество записей или элементов. В ответе списка сопоставьте его с limit и offset.",
    "coupon": "Купон лояльности, привязанный к записи. В модели заказа предпочтительное поле находится в loyaltyInfo.",
    "customCategories": "Пользовательские категории товара. Пустой список или null обозначают отсутствие назначенных категорий.",
    "discounts": "Скидки, связанные с позициями или итогами заказа.",
    "doorphone": "Номер или код домофона по адресу доставки.",
    "endAt": "Дата и время окончания периода или фактического события.",
    "entrance": "Подъезд по адресу доставки.",
    "entities": "Коллекция записей, возвращённых текущей операцией.",
    "flat": "Номер квартиры по адресу доставки.",
    "fontColor": "Цвет текста на кнопке позиции в кассовом интерфейсе.",
    "gln": "Глобальный номер местоположения контрагента. Null обозначает, что номер не задан.",
    "groups": "Группы, входящие в результат или конфигурацию.",
    "guests": "Данные гостей заказа. Гости и покупатель, оформивший заказ, могут отличаться.",
    "height": "Высота элемента. Единица измерения указана в определении модели, если Syrve её приводит.",
    "house": "Номер дома по адресу доставки.",
    "intervals": "Интервалы времени, в которые действует соответствующее расписание или правило.",
    "isMarked": "Признак маркировки товара.",
    "isProcessedExternally": "Указывает, была ли оплата проведена внешней платёжной системой.",
    "itemsFirstStep": "Компоненты первой стадии приготовления: блюда, заготовки или модификаторы.",
    "modifiers": "Модификаторы позиции и их параметры.",
    "nutritions": "Пищевая ценность продукта. В сведениях по подразделениям используется расчёт на 100 г.",
    "organoleptic": "Органолептические характеристики качества готового блюда.",
    "picture": "Изображение записи или его идентификатор. Формат зависит от модели.",
    "prices": "Цена или набор цен по вариантам, указанным во вложенной модели.",
    "priority": "Приоритет записи среди доступных вариантов.",
    "products": "Товары, связанные с сущностью или возвращённые в выборке.",
    "required": "Признак обязательности записи или выбора.",
    "restrictions": "Ограничения, применяемые к записи. Их условия описаны во вложенной модели.",
    "schedules": "Настроенные периоды расписания.",
    "series": "Серия документа или идентификатора соответствующей модели.",
    "sizes": "Варианты размера позиции.",
    "statuses": "Состояния объектов или операций, перечисленные в ответе.",
    "surname": "Фамилия гостя или сотрудника.",
    "tips": "Чаевые, относящиеся к заказу или оплате.",
    "transactions": "Транзакции, относящиеся к запросу.",
    "width": "Ширина элемента. Единица измерения указана в определении модели, если Syrve её приводит.",
}

# Suffixes are exact model names as published by Syrve, with the namespace
# omitted where it does not affect the meaning.
MODEL_FIELDS = {
    ("GetAccessTokenResponse", "token"): "Сессионный ключ из ответа устаревшего обмена по логину API.",
    ("GetOrganizationsRequest", "organizationIds"): "Ограничивает выдачу указанными организациями. Без фильтра Syrve возвращает организации, доступные API-ключу.",
    ("OrganizationsSettingsRequest", "organizationIds"): "Организации, для которых нужны настройки. Если список пропущен, учитываются организации текущего API-ключа.",
    ("OrganizationsSettingsRequest", "parameters"): "Список групп настроек, которые требуется включить в ответ.",
    ("OrganizationsSettingsResponse", "organizations"): "Настройки организаций, выбранных по API-ключу и фильтрам запроса.",
    ("CreateTableOrderRequest", "terminalGroupId"): "Группа касс Syrve POS, в которую направляется заказ.",
    ("CreateTableOrderRequest", "createOrderSettings"): "Управляет параметрами создания заказа. Допустимые настройки перечислены во вложенной модели.",
    ("GetCommandStatusRequest", "organizationId"): "Организация, в которой была отправлена проверяемая команда.",
    ("GetCommandStatusRequest", "correlationId"): "Возьмите значение из ответа на команду, статус которой проверяете.",
    ("GetCommandStatusResponse", "state"): "Состояние обработки команды. InProgress означает, что обработка продолжается. Success и Error означают завершение.",
    ("MenuRequest", "version"): "Версия структуры ответа внешнего меню.",
    ("MenuRequest", "priceCategoryId"): "Ценовая категория, для которой требуется получить меню.",
    ("NomenclatureProductListRequest", "filters"): "Фильтры по полям номенклатуры. Запись должна удовлетворять всем переданным условиям одновременно.",
    ("NomenclatureProductListResponse", "items"): "Карточки товаров на текущей странице.",
    ("NomenclatureProductCreateRequest", "code"): "Код для быстрого поиска товара на кассе. Syrve задаёт диапазон длины от 0 до 8 цифр и требует поле в запросе создания.",
    ("NomenclatureProductUpdateRequest", "code"): "Код для быстрого поиска товара на кассе. Syrve задаёт диапазон длины от 0 до 8 цифр и требует поле в запросе обновления.",
    ("NomenclatureProductCreateResponse", "productId"): "Идентификатор созданной карточки. Используйте его при чтении или обновлении товара.",
    ("NomenclatureProductCreateResponse", "productArticle"): "Артикул созданного товара.",
    ("NomenclatureProductCreateResponse", "message"): "Сообщение Syrve об успешном создании карточки.",
}

ROUTE_FIELDS = {
    ("POST /api/1/access_token", "token"): "Сессионный ключ, выданный по логину API. Передаётся в заголовке Authorization как Bearer-токен.",
    ("POST /api/1/order/create", "correlationId"): "Идентификатор команды создания заказа для последующей проверки результата.",
    ("POST /api/1/deliveries/create", "correlationId"): "Идентификатор команды создания доставки для последующей проверки результата.",
}

FIELD_ROUTES = {
    "organizationId": ("POST /api/1/organizations",),
    "organizationIds": ("POST /api/1/organizations",),
    "terminalGroupId": ("POST /api/1/terminal_groups",),
    "terminalGroupIds": ("POST /api/1/terminal_groups",),
    "externalMenuId": ("POST /api/2/menu",),
    "priceCategoryId": ("POST /api/2/menu",),
    "productId": ("POST /api/nomenclature/v2/product/list",),
    "amountUnitId": ("POST /api/nomenclature/v1/amount-unit/list",),
    "allergenGroupIds": ("POST /api/nomenclature/v1/allergen-group/list",),
    "token": ("POST /api/v2/access_token",),
}

# Entity and attribute terms for compound field names. They describe the
# field's role without inventing validation, units, or catalog routes.
TERMS = {
    "account": "счёт", "accounting": "учёт", "active": "активность",
    "additional": "дополнительные данные", "address": "адрес", "alcohol": "алкоголь",
    "allergen": "аллерген", "amount": "количество", "applied": "применение",
    "approved": "утверждение", "archived": "архивная запись", "area": "зона",
    "article": "артикул", "assembly": "сборка", "balance": "остаток или баланс",
    "bank": "банк", "barcode": "штрихкод", "base": "базовое значение", "basis": "основание",
    "bonus": "бонусы", "building": "здание", "cancel": "отмена", "cash": "наличные",
    "cashbox": "касса", "cashier": "кассир", "category": "категория", "certificate": "сертификат",
    "change": "изменение", "charge": "начисление", "check": "чек", "city": "город",
    "client": "клиент интеграции", "close": "закрытие", "code": "код", "combo": "комбо",
    "comment": "комментарий", "company": "компания", "completed": "завершение",
    "component": "компонент", "conception": "концепция", "confirmed": "подтверждение",
    "contact": "контакт", "container": "фасовка или тара", "cost": "стоимость",
    "costing": "калькуляция", "counteragent": "контрагент", "course": "очерёдность подачи",
    "courier": "курьер", "created": "создание", "creation": "создание", "currency": "валюта",
    "customer": "гость", "data": "данные", "date": "дата", "day": "день",
    "default": "значение по умолчанию", "deleted": "удаление", "delivery": "доставка",
    "department": "подразделение", "description": "описание", "discount": "скидка",
    "dish": "блюдо", "document": "документ", "duration": "длительность", "employee": "сотрудник",
    "enabled": "включение", "error": "ошибка", "event": "событие", "excluded": "исключение",
    "expense": "расход", "expiration": "срок действия", "external": "внешняя система",
    "field": "поле", "filter": "фильтр", "finish": "завершение", "fiscal": "фискальные данные",
    "floor": "этаж", "from": "начальная граница или источник", "group": "группа",
    "guest": "гость", "hidden": "скрытие", "hour": "час", "image": "изображение",
    "income": "приход или доход", "index": "позиция", "info": "сведения",
    "ingredient": "ингредиент", "invoice": "накладная", "item": "позиция",
    "key": "ключ", "kitchen": "кухня", "label": "метка", "language": "язык",
    "latitude": "широта", "license": "лицензия", "limit": "ограничение", "link": "ссылка",
    "longitude": "долгота", "lost": "потеря", "loss": "потери", "loyalty": "лояльность",
    "manual": "ручной ввод", "maximum": "верхняя граница", "menu": "меню",
    "message": "сообщение", "method": "способ", "minimum": "нижняя граница",
    "modifier": "модификатор", "modified": "изменение", "module": "модуль",
    "name": "название", "note": "заметка", "number": "номер", "nutrition": "пищевая ценность",
    "offset": "смещение", "open": "открытие", "operation": "операция", "order": "заказ",
    "organization": "организация", "outgoing": "расходный документ", "owner": "владелец",
    "paid": "оплата", "parent": "родительская запись", "payment": "оплата",
    "percent": "процент", "period": "период", "phone": "телефон", "point": "точка",
    "position": "позиция или должность", "postal": "почтовые данные", "premium": "премия",
    "preset": "настройка отчёта", "price": "цена", "priceList": "прайс-лист",
    "printed": "печать", "product": "товар", "production": "производство",
    "quantity": "количество", "reason": "причина", "region": "регион",
    "report": "отчёт", "reserve": "бронь", "restaurant": "ресторан", "result": "результат",
    "return": "возврат", "revenue": "доход", "revision": "ревизия", "role": "роль",
    "rounding": "округление", "salary": "зарплата", "sale": "продажа", "schedule": "график",
    "section": "секция", "selected": "выбор", "session": "сессия", "settings": "настройки",
    "shift": "смена", "size": "размер", "sort": "сортировка", "source": "источник",
    "start": "начало", "state": "состояние", "status": "статус", "stock": "остаток товара",
    "storage": "склад", "store": "склад", "strategy": "правило обработки",
    "street": "улица", "sum": "сумма", "supplier": "поставщик", "table": "стол",
    "tag": "тег", "tax": "налог", "terminal": "терминал", "text": "текст",
    "time": "время", "timeout": "ожидание ответа", "to": "конечная граница или получатель",
    "total": "итоговое значение", "transaction": "транзакция", "transfer": "перемещение",
    "type": "вид", "unit": "единица измерения", "updated": "обновление", "user": "пользователь",
    "value": "значение", "vat": "НДС", "version": "версия", "volume": "объём",
    "weight": "вес", "writeoff": "списание", "zone": "зона",
}

PREFIXES = {
    "allow": "Разрешает", "can": "Указывает, доступно ли действие", "has": "Указывает наличие",
    "include": "Включает в выборку", "is": "Признак", "return": "Включает в ответ",
    "should": "Определяет, применять ли", "use": "Включает использование",
}

SUFFIXES = {
    "code": "Код", "count": "Количество", "date": "Дата", "id": "Идентификатор",
    "ids": "Список идентификаторов", "info": "Сведения", "name": "Название",
    "number": "Номер", "percent": "Доля в процентах", "price": "Цена", "quantity": "Количество",
    "revision": "Ревизия", "status": "Состояние", "sum": "Денежная сумма", "time": "Время",
    "type": "Вид", "url": "Адрес ресурса", "value": "Значение",
}

STATUS_NOTES = {
    "400": "Syrve отклонила формат, параметры или данные запроса.",
    "401": "Токен отсутствует, недействителен или просрочен, либо API-ключу ограничили доступ.",
    "402": "Доступ ограничен. Проверьте код ошибки, состояние ключа и лицензии.",
    "403": "Вызов запрещён для текущего ключа или организации.",
    "404": "Ресурс не найден. Что именно отсутствует, уточняет ответ Syrve.",
    "405": "HTTP-метод не поддерживается для этого маршрута.",
    "408": "Истекло время, отведённое на обработку запроса.",
    "409": "Запрос конфликтует с существующими данными или состоянием записи.",
    "410": "Ресурс больше недоступен.",
    "422": "Syrve не может обработать переданные данные. Например, выборка может оказаться слишком большой.",
    "423": "Доступ к ресурсу или ключу заблокирован.",
    "429": "Превышен лимит частоты вызовов.",
    "500": "Внутренний сбой Syrve Cloud. Точную причину уточняйте по данным ошибки.",
    "502": "Ошибка шлюза или внутреннего сервиса Syrve.",
    "503": "Сервис сейчас недоступен.",
    "504": "Шлюз не дождался ответа внутреннего сервиса.",
}

NOT_FOUND = {
    "accounting category": "категория бухгалтерского учёта",
    "conception": "концепция",
    "counteragent": "контрагент",
    "counterparty": "контрагент",
    "document": "документ",
    "employee position": "должность сотрудника",
    "measure unit": "единица измерения",
    "payment type": "тип оплаты",
    "preset": "настройка отчёта",
    "price list": "прайс-лист",
}

ASYNC_CREATES = {"POST /api/1/order/create", "POST /api/1/deliveries/create"}


def field_words(name):
    return [word.lower() for word in re.findall(
        r"[A-Z]+(?=[A-Z][a-z]|[0-9]|$)|[A-Z]?[a-z]+|[0-9]+", name,
    )]


def term_list(words):
    known = sum(word in TERMS or word.isdecimal() for word in words)
    if known == 0:
        return ""
    return " / ".join(TERMS.get(word, f"`{word}`" if not word.isdecimal() else word) for word in words)


def structural_meaning(field, schema):
    words = field_words(field)
    if not words:
        return ""
    prefix, suffix = words[0], words[-1]
    if prefix in PREFIXES and len(words) > 1:
        qualifier = term_list(words[1:])
        if qualifier:
            return f"{PREFIXES[prefix]} — {qualifier}."
    if suffix in SUFFIXES and len(words) > 1:
        qualifier = term_list(words[:-1]) or f"`{''.join(words[:-1])}`"
        return f"{SUFFIXES[suffix]} — {qualifier}."
    shape = "Список" if schema.get("type") == "array" else "Данные"
    if schema.get("type") in ("boolean", "bool"):
        shape = "Признак"
    if schema.get("format") == "uuid" or schema.get("type") == "uuid":
        shape = "Идентификатор"
    qualifier = term_list(words)
    return f"{shape} — {qualifier}." if qualifier else ""


def reference_targets(field, description, route):
    targets = list(FIELD_ROUTES.get(field, ()))
    for match in re.finditer(r"(?<![\w/])/?api/[a-zA-Z0-9/_-]+", description):
        targets.append("POST /" + match[0].lstrip("/").rstrip("/"))
    if field == "correlationId":
        if route in ASYNC_CREATES:
            targets.append("POST /api/1/commands/status")
        elif route == "POST /api/1/commands/status":
            targets.extend(sorted(ASYNC_CREATES))
    return dict.fromkeys(target for target in targets if target != route)


def field_description(field, schema, model, route, operation_links=None, link_prefix=""):
    description = unescape(schema.get("description", "") or "")
    meaning = ROUTE_FIELDS.get((route, field))
    meaning = meaning or MODEL_FIELDS.get((model.rsplit(".", 1)[-1], field))
    meaning = meaning or FIELDS.get(field) or structural_meaning(field, schema)
    if not meaning:
        meaning = "Подробности приведены в описании схемы OpenAPI." if description.strip() else "Syrve не уточняет назначение поля в OpenAPI."
    # Extract factual notes from the vendor text while keeping the wording here
    # original and retaining the exact values, units, and integration links.
    allowed_range = re.search(r"allowed values:\s*(\d+)\s+to\s+(\d+)", description, re.I)
    if allowed_range:
        meaning += f" Допустимые значения от {allowed_range[1]} до {allowed_range[2]}."
    if field in {"width", "height"} and re.search(r"\bin px\b|\bin pixels\b", description, re.I):
        meaning += " Значение задаётся в пикселях."
    if schema.get("format") in {"date", "date-time", "yyyy-MM-dd HH:mm:ss.fff"}:
        if re.search(r"\bUTC\b", description):
            meaning += " В OpenAPI указано время UTC."
        elif re.search(r"\blocal time\b", description, re.I):
            meaning += " В OpenAPI указано местное время."
    if operation_links:
        links = [f"[{operation_links[target][0]}]({link_prefix}{operation_links[target][1]})"
                 for target in reference_targets(field, description, route) if target in operation_links]
        if links:
            meaning += " См. " + ", ".join(links) + "."
    return meaning


def response_condition(route, status, description):
    source = (description or "").strip().lower()
    if status.startswith("2"):
        if route in ASYNC_CREATES:
            return "Syrve приняла команду. Результат обработки заказа проверяйте отдельно."
        if route == "POST /api/1/commands/status":
            return "Получено состояние команды. В JSON возможен итог Error."
        if status == "201":
            return "Syrve сообщает о создании объекта."
        return "Запрос обработан. Формат результата указан ниже."
    if status == "400":
        if "already paid" in source:
            return "Ошибка валидации, пустое или неверное JSON-тело, либо счёт уже оплачен."
        if "invoice not paid" in source:
            return "Данные не прошли проверку, JSON не разобран или у счёта ещё нет оплаты."
        if "document not found" in source:
            return "Ошибка валидации, отсутствие или неверный формат JSON либо документ не найден."
        if "empty body" in source:
            return "Данные не прошли проверку, тело отсутствует или JSON не разобран."
        if "price list validation" in source:
            return "Syrve отклонила входные данные или содержимое прайс-листа."
    if status == "401" and route == "POST /api/1/access_token":
        return "Syrve отклонила обмен v1. Проверьте логин API и доступ интеграции."
    if status == "401" and route == "POST /api/v2/access_token":
        return "Syrve отклонила обмен токена. Проверьте учётные данные, ограничения ключа и состояние лицензии."
    if status == "403":
        if "scope" in source:
            return "Переданная организация недоступна с текущим API-ключом."
        if "method not allowed" in source:
            return "Описание этого статуса в OpenAPI указывает на HTTP-метод. Сверьте фактический запрос и сообщение Syrve."
    if status == "404":
        entity = source.removesuffix(" not found")
        if entity in NOT_FOUND:
            return f"Не найдена сущность «{NOT_FOUND[entity]}». Проверьте идентификатор и организацию."
    if status == "409":
        if "draft status" in source:
            return "Документ вышел из состояния черновика NEW. Редактирование возможно в состоянии черновика."
        if "counteragent" in source:
            return "Контрагент с совпадающими уникальными реквизитами уже существует. Проверьте код, GLN, ИНН и имя."
    if status == "410" and route == "POST /api/1/commands/status":
        return "Команда с переданным correlationId отсутствует или срок хранения её статуса истёк."
    if status in {"502", "504"} and "rms" in source:
        if status == "502":
            return "Syrve описывает этот ответ как технический сбой RMS."
        return "Syrve не получила ответ от RMS за отведённое время."
    return STATUS_NOTES.get(status, "OpenAPI перечисляет статус. Ищите конкретную причину в теле ошибки.")
