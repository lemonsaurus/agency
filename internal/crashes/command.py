# Prints the tmux command whose execution crashed the server, read from the
# command queue item in the stack. gdb runs this after the backtrace.
import gdb


def _frame():
    f = gdb.newest_frame()
    while f is not None:
        if f.name() == 'cmdq_fire_command':
            return f
        f = f.older()
    return None


def _walk(n, out):
    if int(n) == 0:
        return
    _walk(n['entry']['rbe_left'], out)
    out.append(n)
    _walk(n['entry']['rbe_right'], out)


def _value(v):
    if int(v['type']) == 1:
        return v['string'].string()
    return '{commands}'


def failing_command():
    f = _frame()
    if f is None:
        return None
    f.select()
    cmd = gdb.parse_and_eval('item')['cmd']
    parts = [cmd['entry']['name'].string()]
    args = cmd['args']
    nodes = []
    _walk(args['tree']['rbh_root'], nodes)
    for n in nodes:
        parts.append('-' + chr(int(n['flag'])))
        v = n['values']['tqh_first']
        while int(v) != 0:
            parts.append(_value(v))
            v = v['entry']['tqe_next']
    for i in range(int(args['count'])):
        parts.append(_value(args['values'][i]))
    return ' '.join(parts)


try:
    print('FAILING-COMMAND: %s' % failing_command())
except Exception as e:
    print('FAILING-COMMAND: unavailable (%s)' % e)
