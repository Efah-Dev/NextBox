.pragma library

// A list that keeps its rows. A view fed with a new JavaScript list makes
// every row anew, so no row can come, go or change its place visibly, and
// what a row knew by itself (the pointer on it) is lost. Instead the view
// gets a ListModel of { uid } rows, and that model is changed to match the
// new list: drop() takes out the rows whose key is gone, place() moves the
// others to where they now stand and puts the new ones in. A row finds what
// it shows by its uid.
//
// model: the ListModel. order: a plain array of the keys in it, in its
// order, kept beside it (reading the model back row by row is slow).
// keys: the keys of the new list, each once, in its order.
// After drop() and place(), model and order hold exactly `keys`.

function drop(model, order, keys) {
    var want = {}, i
    for (i = 0; i < keys.length; i++) want[keys[i]] = true
    for (i = order.length - 1; i >= 0; i--) if (want[order[i]] !== true) { model.remove(i); order.splice(i, 1) }
}

function place(model, order, keys) {
    for (var i = 0; i < keys.length; i++) {
        if (order[i] === keys[i]) continue
        var j = order.indexOf(keys[i], i + 1)
        if (j >= 0) { model.move(j, i, 1); order.splice(i, 0, order.splice(j, 1)[0]) }
        else { model.insert(i, { uid: keys[i] }); order.splice(i, 0, keys[i]) }
    }
}

// the model filled as a whole (the view should be given it anew: nothing then moves)
function fill(model, order, keys) {
    model.clear()
    if (keys.length) model.append(keys.map(function (k) { return { uid: k } }))
    order.length = 0
    for (var i = 0; i < keys.length; i++) order.push(keys[i])
}

// how many of the keys in `order` are still in `keys`
function staying(order, keys) {
    var want = {}, n = 0, i
    for (i = 0; i < keys.length; i++) want[keys[i]] = true
    for (i = 0; i < order.length; i++) if (want[order[i]] === true) n++
    return n
}

// The keys of a list of objects by their id, each once (an id that comes
// twice gets a mark, so that each entry still has a row of its own), and the
// entries by those keys: { keys, map }.
function index(list) {
    var map = {}, keys = new Array(list.length)
    for (var i = 0; i < list.length; i++) {
        var k = String(list[i].id)
        while (map[k] !== undefined) k += "'"
        map[k] = list[i]
        keys[i] = k
    }
    return { keys: keys, map: map }
}
