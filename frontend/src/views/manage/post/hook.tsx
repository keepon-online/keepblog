import dayjs from "dayjs";
import { message } from "@/utils/message";
import {
  getPostList,
  deletePost,
  updatePostTop,
  updatePostPublish,
  updateCover,
  updateAllCover,
  type PostState
} from "@/api/post";
import { getCategoryList } from "@/api/category";
import { ElMessageBox } from "element-plus";
import type { PaginationProps } from "@pureadmin/table";
import { reactive, ref, computed, onMounted, h } from "vue";
import { useRouter } from "vue-router";

// 列表状态标签的文案与样式，与后端派生的 state 一一对应
const STATE_META: Record<PostState, { text: string; type: "info" | "warning" | "success" }> = {
  draft: { text: "草稿", type: "info" },
  scheduled: { text: "定时", type: "warning" },
  published: { text: "已发布", type: "success" }
};

export function usePost() {
  const router = useRouter();
  const form = reactive({
    title: undefined,
    categoryId: undefined,
    state: undefined as PostState | "" | undefined
  });
  const dataList = ref([]);
  const categories = ref([]);
  const selectedRows = ref([]);
  const batchLoading = ref(false);
  const loading = ref(true);
  const switchLoadMap = ref({});
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: 10,
    pageSizes: [10, 15, 20, 50, 100],
    currentPage: 1,
    background: true
  });

  const columns: TableColumnList = [
    {
      type: "selection",
      width: 50,
      align: "left"
    },
    {
      label: "序号",
      type: "index",
      width: 60
    },
    {
      label: "文章详情",
      prop: "title",
      minWidth: 280,
      align: "left",
      cellRenderer: ({ row }) => (
        <div class="flex items-center gap-3 py-1">
          <div class="relative flex-shrink-0" style="width: 54px; height: 38px;">
            {row.coverImage ? (
              <el-image
                src={row.coverImage}
                fit="cover"
                loading="lazy"
                preview-teleported
                preview-src-list={[row.coverImage]}
                style="width: 54px; height: 38px; border-radius: 6px; border: 1px solid var(--el-border-color-lighter);"
              />
            ) : (
              <div
                style="width: 54px; height: 38px; border-radius: 6px; background: linear-gradient(135deg, rgba(64,158,255,0.15), rgba(54,163,247,0.3)); display: flex; align-items: center; justify-content: center; color: var(--el-color-primary); font-size: 16px;"
              >
                📄
              </div>
            )}
            {row.top === 1 ? (
              <span
                style="position: absolute; top: -4px; left: -4px; background: #e6a23c; color: #fff; font-size: 10px; font-weight: bold; padding: 1px 4px; border-radius: 4px; box-shadow: 0 1px 4px rgba(0,0,0,0.2);"
              >
                TOP
              </span>
            ) : null}
          </div>

          <div class="flex flex-col min-w-0 flex-1">
            <div
              class="font-semibold text-sm cursor-pointer hover:text-primary transition-colors duration-200 truncate"
              style="color: var(--el-text-color-primary);"
              title={row.title}
              onClick={() => handleUpdate(row)}
            >
              {row.title}
            </div>
            <div class="flex items-center gap-3 text-xs mt-1" style="color: var(--el-text-color-placeholder);">
              {row.series ? (
                <span class="px-1.5 py-0.5 rounded text-[11px]" style="background: rgba(103,194,58,0.1); color: #67c23a;">
                  📚 {row.series}
                </span>
              ) : null}
              <span>👁️ {row.readCount ?? 0} 阅读</span>
              <span>📝 {row.wordCount ?? 0} 字</span>
            </div>
          </div>
        </div>
      )
    },
    {
      label: "所属分类",
      prop: "categoryName",
      width: 130,
      cellRenderer: ({ row }) => (
        <el-tag size="small" effect="plain" type="primary">
          {row.categoryName || "未分类"}
        </el-tag>
      )
    },
    {
      label: "发布状态",
      width: 130,
      cellRenderer: scope => {
        const meta =
          STATE_META[scope.row.state as PostState] ?? STATE_META.draft;
        return (
          <div class="flex flex-col items-center gap-1">
            <el-tooltip
              content={
                scope.row.state === "scheduled" && scope.row.pubTime
                  ? `将在 ${dayjs.unix(scope.row.pubTime).format("YYYY-MM-DD HH:mm")} 发布`
                  : "当前发布状态"
              }
              placement="top"
            >
              <el-tag size="small" type={meta.type} effect="light">
                {meta.text}
              </el-tag>
            </el-tooltip>
            {scope.row.state === "scheduled" ? (
              // 定时文章不能直接拨开关下线（还没上线），提供"立即发布"马上让它可见
              <el-button
                class="reset-margin"
                link
                type="primary"
                size="small"
                loading={switchLoadMap.value[scope.index]?.loading}
                onClick={() => onPublishNow(scope as any)}
              >
                立即发布
              </el-button>
            ) : (
              <el-switch
                size="default"
                loading={switchLoadMap.value[scope.index]?.loading}
                v-model={scope.row.published}
                active-value={1}
                inactive-value={0}
                active-text="公开"
                inactive-text="草稿"
                inline-prompt
                onChange={() => onPublishChange(scope as any)}
              />
            )}
          </div>
        );
      }
    },
    {
      label: "置顶状态",
      width: 110,
      cellRenderer: scope => (
        <el-switch
          size="default"
          loading={switchLoadMap.value[scope.index]?.loading}
          v-model={scope.row.top}
          active-value={1}
          inactive-value={0}
          active-text="置顶"
          inactive-text="普通"
          inline-prompt
          onChange={() => onTopChange(scope as any)}
        />
      )
    },
    {
      label: "发布时间",
      width: 160,
      prop: "createTime",
      formatter: ({ createTime }) =>
        createTime ? dayjs.unix(createTime).format("YYYY-MM-DD HH:mm") : "-"
    },
    {
      label: "操作",
      fixed: "right",
      width: 180,
      slot: "operation"
    }
  ];

  const buttonClass = computed(() => {
    return [
      "!h-[26px]",
      "reset-margin",
      "!text-gray-500",
      "dark:!text-white",
      "dark:hover:!text-primary"
    ];
  });

  function onPublishChange({ row }) {
    const targetStatus = row.published;
    const previousStatus = targetStatus === 1 ? 0 : 1;
    const actionText = targetStatus === 1 ? "公开发布" : "设为草稿";
    // 接口失败时开关要拨回去，否则界面状态与实际发布状态不一致
    const revert = () => {
      row.published = previousStatus;
    };
    ElMessageBox.confirm(
      `确认要将文章【<strong style='color:var(--el-color-primary)'>${row.title}</strong>】${actionText}吗?`,
      "状态变更提示",
      {
        confirmButtonText: "确定",
        cancelButtonText: "取消",
        type: "warning",
        dangerouslyUseHTMLString: true,
        draggable: true
      }
    )
      .then(async () => {
        try {
          const r = await updatePostPublish({
            postId: row.postId,
            published: targetStatus
          });
          if (r.code === 200) {
            message(`已成功${actionText}`, { type: "success" });
          } else {
            message(r.message, { type: "error" });
            revert();
          }
        } catch (e: any) {
          message(e?.message || `${actionText}失败`, { type: "error" });
          revert();
        }
      })
      .catch(() => {
        revert();
      });
  }

  // 定时文章"立即发布"：publishNow 会让服务端把发布时间重置为现在，立即上线
  function onPublishNow({ row, index }) {
    const loading = switchLoadMap.value[index] ?? { loading: false };
    switchLoadMap.value[index] = { ...loading, loading: true };
    ElMessageBox.confirm(
      `确认要立即发布文章【<strong style='color:var(--el-color-primary)'>${row.title}</strong>】吗? 发布时间将重置为现在。`,
      "立即发布提示",
      {
        confirmButtonText: "确定",
        cancelButtonText: "取消",
        type: "warning",
        dangerouslyUseHTMLString: true,
        draggable: true
      }
    )
      .then(async () => {
        try {
          const r = await updatePostPublish({
            postId: row.postId,
            published: 1,
            publishNow: true
          });
          if (r.code === 200) {
            message("已成功立即发布", { type: "success" });
            // 本地同步状态，避免整表刷新
            row.state = "published";
            row.published = 1;
          } else {
            message(r.message, { type: "error" });
          }
        } catch (e: any) {
          message(e?.message || "立即发布失败", { type: "error" });
        } finally {
          switchLoadMap.value[index] = { ...loading, loading: false };
        }
      })
      .catch(() => {
        // 用户取消：无需回滚任何状态，仅复位按钮 loading
        switchLoadMap.value[index] = { ...loading, loading: false };
      });
  }

  function onTopChange({ row }) {
    const targetTop = row.top;
    const previousTop = targetTop === 1 ? 0 : 1;
    const actionText = targetTop === 1 ? "置顶" : "取消置顶";
    const revert = () => {
      row.top = previousTop;
    };
    ElMessageBox.confirm(
      `确认要将文章【<strong style='color:var(--el-color-primary)'>${row.title}</strong>】${actionText}吗?`,
      "置顶调整提示",
      {
        confirmButtonText: "确定",
        cancelButtonText: "取消",
        type: "warning",
        dangerouslyUseHTMLString: true,
        draggable: true
      }
    )
      .then(async () => {
        try {
          const r = await updatePostTop({
            postId: row.postId,
            top: targetTop
          });
          if (r.code === 200) {
            message(`已成功${actionText}`, { type: "success" });
          } else {
            message(r.message, { type: "error" });
            revert();
          }
        } catch (e: any) {
          message(e?.message || `${actionText}失败`, { type: "error" });
          revert();
        }
      })
      .catch(() => {
        revert();
      });
  }

  async function handleUpdate(row) {
    const id = row.postSlug || row.postId;
    if (!id) {
      message("无法获取文章标识", { type: "warning" });
      return;
    }
    await router.push({
      name: "内容编辑",
      params: { id: String(id) }
    });
  }

  async function handleUpdateCoverImage(row) {
    const id = row.postSlug || row.postId;
    if (!id) return;
    const res = await updateCover(String(id));
    if (res.code === 200) {
      message("封面已更换", { type: "success" });
      await onSearch();
    } else {
      message(res.message || "更换封面失败", { type: "error" });
    }
  }

  async function handleUpdateAllCoverImage() {
    // 全量换封面会覆盖所有已发布文章的现有封面，先确认
    try {
      await ElMessageBox.confirm(
        "将把全部已发布文章的封面换成随机图片，已手动设置的封面也会被覆盖，是否继续？",
        "全量刷新封面",
        { type: "warning", confirmButtonText: "全部更换", cancelButtonText: "取消" }
      );
    } catch {
      return;
    }
    const res = await updateAllCover();
    if (res.code === 200) {
      message("已全量刷新封面", { type: "success" });
      await onSearch();
    } else {
      message(res.message || "全量刷新封面失败", { type: "error" });
    }
  }

  async function handleDelete(row) {
    const id = row.postSlug || row.postId;
    if (!id) return;
    const res = await deletePost(String(id));
    if (res.code === 200) {
      message("删除成功", { type: "success" });
      await onSearch();
    } else {
      message(res.message || "删除失败", { type: "error" });
    }
  }

  // 逐条执行批量操作：单条失败不中断后续，返回失败文章的标题
  async function runBatch(
    rows: any[],
    action: (row: any) => Promise<{ code: number; message?: string } | undefined>
  ) {
    const failed: string[] = [];
    for (const row of rows) {
      try {
        const res = await action(row);
        if (res?.code !== 200) failed.push(row.title || String(row.postId));
      } catch {
        failed.push(row.title || String(row.postId));
      }
    }
    return failed;
  }

  function reportBatch(actionText: string, total: number, failed: string[]) {
    if (failed.length === 0) {
      message(`已成功批量${actionText} ${total} 篇`, { type: "success" });
      return;
    }
    const succeeded = total - failed.length;
    if (succeeded === 0) {
      message(`批量${actionText}全部失败（${total} 篇）`, { type: "error" });
      return;
    }
    const preview =
      failed.length > 3 ? `${failed.slice(0, 3).join("、")} 等` : failed.join("、");
    message(
      `批量${actionText}完成：成功 ${succeeded} 篇，失败 ${failed.length} 篇（${preview}）`,
      { type: "warning" }
    );
  }

  // 批量设为发布 / 草稿
  const handleBatchPublish = async (status: 0 | 1) => {
    if (selectedRows.value.length === 0) return;
    const text = status === 1 ? "发布" : "下架为草稿";
    try {
      await ElMessageBox.confirm(
        `确认将选中的 ${selectedRows.value.length} 篇文章批量${text}吗?`,
        "批量操作确认",
        { type: "warning" }
      );
    } catch {
      return;
    }
    batchLoading.value = true;
    try {
      const rows = [...selectedRows.value];
      const failed = await runBatch(rows, item =>
        updatePostPublish({ postId: item.postId, published: status })
      );
      reportBatch(text, rows.length, failed);
      await onSearch();
    } finally {
      batchLoading.value = false;
    }
  };

  // 批量删除
  const handleBatchDelete = async () => {
    if (selectedRows.value.length === 0) return;
    try {
      await ElMessageBox.confirm(
        `确定要永久删除选中的 ${selectedRows.value.length} 篇文章吗？此操作不可逆！`,
        "批量删除警示",
        {
          type: "warning",
          confirmButtonText: "确认删除",
          cancelButtonText: "取消"
        }
      );
    } catch {
      return;
    }
    batchLoading.value = true;
    try {
      const rows = [...selectedRows.value];
      const failed = await runBatch(rows, async item => {
        const id = item.postSlug || item.postId;
        return id ? deletePost(String(id)) : undefined;
      });
      reportBatch("删除", rows.length, failed);
      await onSearch();
    } finally {
      batchLoading.value = false;
    }
  };

  const handleSelectionChange = (rows: any) => {
    selectedRows.value = rows;
  };

  async function handleCurrentChange(val: number) {
    loading.value = true;
    pagination.currentPage = val;
    const params = {
      pageNum: pagination.currentPage,
      pageSize: pagination.pageSize,
      title: form.title,
      categoryId: form.categoryId,
      state: form.state
    };
    try {
      const { payload } = await getPostList(params);
      dataList.value = payload.list || [];
      pagination.total = payload.total || 0;
    } finally {
      loading.value = false;
    }
  }

  function onSizeChange(val: number) {
    pagination.pageSize = val;
    onSearch();
  }

  async function onSearch() {
    loading.value = true;
    const params = {
      pageNum: 1,
      pageSize: pagination.pageSize,
      title: form.title,
      categoryId: form.categoryId,
      state: form.state
    };
    try {
      const { payload } = await getPostList(params);
      dataList.value = payload.list || [];
      pagination.total = payload.total || 0;
    } finally {
      loading.value = false;
    }
  }

  const resetForm = formEl => {
    if (!formEl) return;
    formEl.resetFields();
    onSearch();
  };

  onMounted(() => {
    onSearch();
    getCategoryList().then(res => {
      categories.value = res.payload || [];
    });
  });

  return {
    form,
    loading,
    columns,
    dataList,
    pagination,
    buttonClass,
    categories,
    selectedRows,
    batchLoading,
    handleSelectionChange,
    handleBatchPublish,
    handleBatchDelete,
    onSearch,
    resetForm,
    handleUpdate,
    handleDelete,
    onSizeChange,
    handleUpdateAllCoverImage,
    handleUpdateCoverImage,
    handleCurrentChange
  };
}
