package ShopSystem {
    private import ShopParts::*;

    part shop {
        part storefront : Storefront;
        part warehouse : Warehouse;
        connect storefront.orders to warehouse.orders;
    }

    state def OrderStates {
        entry; then pending;
        state pending;
        transition pending then shipped;
        state shipped;
    }
}
