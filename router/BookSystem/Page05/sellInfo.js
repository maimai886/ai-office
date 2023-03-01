const express = require('express');
const router = express.Router();
const sellInfoController = require('../../../controllers/BooksySystem/Page05/sellInfoController')

/**
 * 出荷明細を検索処理router
 */
router.post('/sellInfo', sellInfoController.sellInfo);

module.exports = router;