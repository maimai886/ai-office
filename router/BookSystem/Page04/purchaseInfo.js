const express = require('express');
const router = express.Router();
const purchaseInfoController = require('../../../controllers/BooksySystem/Page04/purchaseInfoController')

/**
 * 出荷明細を検索処理router
 */
router.post('/purchaseInfo', purchaseInfoController.purchaseInfo);

module.exports = router;