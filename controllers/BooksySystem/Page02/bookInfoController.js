const db = require('../../../config/db');

/**
 * 本を検索
 */
exports.bookInfo = (req, res) => {

    console.log('******     bookInfo   start    ******');
    // page = (page - 1) * size;
    const pageSql = `
      select * from book_info
      `;

    db.query(pageSql, (err, result) => {
        if (err) {
            console.log('bookInfoERR', err);
            return res.send({ code: 1, message: err.message });
        }

        console.log('******     musicTabInfo sucess end    ******');
        res.send({

            code: 0,
            data: {
                bookInfo: result,
            },
        });
    });
}