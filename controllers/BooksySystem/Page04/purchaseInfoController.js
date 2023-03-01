const moment = require('moment/moment');
const db = require('../../../config/db');

/**
 * 出荷明細を検索
 */
exports.purchaseInfo = (req, res) => {

    console.log('******     purchaseInfo   start    ******');

    const purchaseSql = `
      select * from purchase_info
      `;


    const bookSql = `
    select * from book_info
    `;

    db.query(purchaseSql, (err, purchaseResult) => {
        if (err) {
            console.log('purchaseERR', err);
            return res.send({ code: 1, message: err.message });
        }

        console.log('******     purchase sucess end    ******');

        db.query(bookSql, (err, bookResult) => {

            if (err) {
                console.log('purchaseERR', err);
                return res.send({ code: 1, message: err.message });
            }

            purchaseResult.map((item) => {
                const price = bookResult.find(res => item.bk_sql_no === res.sql_no).price
                item.key = item.sql_no
                item.price = price
                item.book_name = bookResult.find(res => item.bk_sql_no === res.sql_no).book_name
                item.total = item.amount * price
                item.purchase_date = moment(item.purchase_date).format('YYYY/MM/DD');
            })

            // console.log('purchaseResult', purchaseResult)//
            // console.log('bookResult', bookResult)
            res.send({

                code: 0,
                data: {
                    purchaseInfo: purchaseResult,
                },
            });
        })
    });
}