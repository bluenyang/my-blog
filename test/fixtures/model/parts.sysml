package ShopParts {
    doc /* 가게 모델의 부품을 정의한다 */

    // 한국어 주석 줄도 그대로 읽혀야 한다
    port def OrderPort;

    part def Storefront {
        port orders : OrderPort;
    }

    part def Warehouse {
        port orders : ~OrderPort;
    }
}
