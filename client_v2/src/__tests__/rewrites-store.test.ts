import { describe, it, expect, vi, beforeEach } from 'vitest';

const mocks = vi.hoisted(() => ({
    rewriteList: vi.fn(),
    rewriteSettingsGet: vi.fn(),
    rewriteSettingsUpdate: vi.fn(),
    addErrorToast: vi.fn(),
    addSuccessToast: vi.fn(),
    createUndoToast: vi.fn(),
}));

vi.mock('panel/api/generated', () => ({
    rewriteList: mocks.rewriteList,
    rewriteAdd: vi.fn(),
    rewriteUpdate: vi.fn(),
    rewriteDelete: vi.fn(),
    rewriteSettingsGet: mocks.rewriteSettingsGet,
    rewriteSettingsUpdate: mocks.rewriteSettingsUpdate,
}));
vi.mock('panel/stores/toasts', () => ({
    addErrorToast: mocks.addErrorToast,
    addSuccessToast: mocks.addSuccessToast,
    createUndoToast: mocks.createUndoToast,
}));
vi.mock('panel/common/intl', async () =>
    (await import('panel/__tests__/helpers/copy')).createIntlMock(),
);

import {
    getRewritesList,
    getRewriteSettings,
    updateRewriteSettings,
    rewritesState,
} from 'panel/stores/rewrites';
import { resetStore } from 'panel/__tests__/helpers/resetStore';

describe('getRewritesList — initialized flag', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        resetStore(rewritesState, { initialized: false });
    });

    it('marks initialized after a successful request', async () => {
        mocks.rewriteList.mockResolvedValue([]);

        await getRewritesList();

        expect(rewritesState.initialized).toBe(true);
    });

    it('marks initialized after a failed request so the loader cannot get stuck', async () => {
        mocks.rewriteList.mockRejectedValue(new Error('network'));

        await getRewritesList();

        expect(rewritesState.initialized).toBe(true);
        expect(mocks.addErrorToast).toHaveBeenCalled();
    });
});

describe('rewrite settings — auto_ptr', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        resetStore(rewritesState, { enabled: true, autoPtr: true });
    });

    it('loads both enabled and auto_ptr from settings API', async () => {
        mocks.rewriteSettingsGet.mockResolvedValue({ enabled: true, auto_ptr: false });

        await getRewriteSettings();

        expect(rewritesState.enabled).toBe(true);
        expect(rewritesState.autoPtr).toBe(false);
    });

    it('updates auto_ptr without clobbering enabled', async () => {
        mocks.rewriteSettingsUpdate.mockResolvedValue(undefined);

        await updateRewriteSettings({ auto_ptr: false });

        expect(mocks.rewriteSettingsUpdate).toHaveBeenCalledWith({ auto_ptr: false });
        expect(rewritesState.enabled).toBe(true);
        expect(rewritesState.autoPtr).toBe(false);
    });
});
